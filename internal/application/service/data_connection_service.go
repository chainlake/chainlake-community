package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/Tencent/WeKnora/internal/utils"
	"gorm.io/gorm"
)

var (
	// ErrDataConnectionNotFound is returned when the id is unknown in the
	// caller's workspace. Unknown ids and other tenants' rows are
	// indistinguishable by design.
	ErrDataConnectionNotFound = errors.New("data connection not found")
)

// dataConnectionService implements interfaces.DataConnectionService.
type dataConnectionService struct {
	repo interfaces.DataConnectionRepository
}

// NewDataConnectionService creates the data-connection service.
func NewDataConnectionService(repo interfaces.DataConnectionRepository) interfaces.DataConnectionService {
	return &dataConnectionService{repo: repo}
}

// nonSecretPreviewKeys are the only config keys ever returned to clients.

// encryptConfig encrypts every non-empty string value for storage. Plaintext
// passthrough when SYSTEM_AES_KEY is unset matches the DataSource convention.
func encryptConfig(cfg map[string]string) (types.JSON, error) {
	out := make(map[string]string, len(cfg))
	key := utils.GetAESKey()
	for k, v := range cfg {
		if v == "" {
			out[k] = ""
			continue
		}
		if key == nil {
			out[k] = v
			continue
		}
		enc, err := utils.EncryptAESGCM(v, key)
		if err != nil {
			return nil, err
		}
		out[k] = enc
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return types.JSON(raw), nil
}

// decryptConfig resolves stored values for actual use. A missing/rotated key
// fails loudly here (never hand ciphertext to the database as a credential).
func decryptConfig(stored types.JSON) (map[string]string, error) {
	if len(stored) == 0 {
		return map[string]string{}, nil
	}
	var raw map[string]string
	if err := json.Unmarshal(stored, &raw); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if v == "" {
			out[k] = ""
			continue
		}
		plain, err := utils.DecryptStoredSecret(v)
		if err != nil {
			return nil, fmt.Errorf("credential %q cannot be decrypted: %w", k, err)
		}
		out[k] = plain
	}
	return out, nil
}

// fingerprintOf identifies a connection endpoint for display/dedup. Secrets
// never participate.
func fingerprintOf(dbType string, cfg map[string]string) string {
	parts := []string{strings.ToLower(strings.TrimSpace(dbType))}
	for _, k := range []string{"host", "port", "user", "username", "database", "schema", "path"} {
		parts = append(parts, k+"="+strings.TrimSpace(cfg[k]))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

func validateConnectionInput(name, dbType string, cfg map[string]string) error {
	if strings.TrimSpace(name) == "" {
		return apperrors.NewValidationError("name is required")
	}
	if len(name) > 255 {
		return apperrors.NewValidationError("name must be at most 255 characters")
	}
	if strings.TrimSpace(dbType) == "" {
		return apperrors.NewValidationError("db_type is required")
	}
	if len(cfg) == 0 {
		return apperrors.NewValidationError("config must not be empty")
	}
	return nil
}

// toPreview decrypts leniently: one undecryptable row must not hide the rest
// of the workspace's connections from the list endpoint.
func (s *dataConnectionService) toPreview(ctx context.Context, row *types.DataConnection) types.DataConnectionPreview {
	cfg, err := decryptConfig(row.ConfigJSON)
	if err != nil {
		logger.Warnf(ctx, "[DataConnection] decrypt failed for %s, previewing without config", row.ID)
		cfg = map[string]string{}
	}
	return row.Preview(cfg)
}

func (s *dataConnectionService) resolveStored(ctx context.Context, id string) (*types.DataConnection, map[string]string, error) {
	tenantID := types.MustTenantIDFromContext(ctx)
	row, err := s.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrDataConnectionNotFound
		}
		return nil, nil, err
	}
	if row == nil {
		return nil, nil, ErrDataConnectionNotFound
	}
	cfg, err := decryptConfig(row.ConfigJSON)
	if err != nil {
		return nil, nil, err
	}
	return row, cfg, nil
}

func mapConnectorError(op string, err error) error {
	var up *connectorUpstreamError
	if errors.As(err, &up) {
		if up.status >= 400 && up.status < 500 {
			return apperrors.NewBadRequestError(up.message)
		}
		return apperrors.NewServiceUnavailableError(fmt.Sprintf("connector %s failed", op)).
			WithDetails(up.message)
	}
	return err
}

func nowUTC() time.Time { return time.Now().UTC() }

func itoa(n int) string { return strconv.Itoa(n) }

func (s *dataConnectionService) List(ctx context.Context) ([]types.DataConnectionPreview, error) {
	tenantID := types.MustTenantIDFromContext(ctx)
	rows, err := s.repo.ListByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]types.DataConnectionPreview, 0, len(rows))
	for _, row := range rows {
		out = append(out, s.toPreview(ctx, row))
	}
	return out, nil
}

func (s *dataConnectionService) Get(ctx context.Context, id string) (types.DataConnectionPreview, error) {
	row, _, err := s.resolveStored(ctx, id)
	if err != nil {
		return types.DataConnectionPreview{}, err
	}
	return s.toPreview(ctx, row), nil
}

func (s *dataConnectionService) Create(ctx context.Context, name, dbType string, config map[string]string) (types.DataConnectionPreview, error) {
	if err := validateConnectionInput(name, dbType, config); err != nil {
		return types.DataConnectionPreview{}, err
	}
	tenantID := types.MustTenantIDFromContext(ctx)
	createdBy, _ := types.UserIDFromContext(ctx)

	// Verify against the live database before persisting.
	if err := testConnectorConfig(ctx, dbType, config); err != nil {
		return types.DataConnectionPreview{}, mapConnectorError("test", err)
	}

	stored, err := encryptConfig(config)
	if err != nil {
		return types.DataConnectionPreview{}, err
	}
	now := nowUTC()
	row := &types.DataConnection{
		TenantID:     tenantID,
		Name:         strings.TrimSpace(name),
		DBType:       strings.TrimSpace(dbType),
		ConfigJSON:   stored,
		Status:       types.DataConnectionStatusActive,
		Fingerprint:  fingerprintOf(dbType, config),
		LastTestedAt: &now,
		LastTestOK:   true,
		ErrorMessage: "",
		CreatedBy:    createdBy,
	}
	if err := s.repo.Create(ctx, row); err != nil {
		return types.DataConnectionPreview{}, err
	}
	return s.toPreview(ctx, row), nil
}

func (s *dataConnectionService) Update(ctx context.Context, id, name string, config map[string]string) (types.DataConnectionPreview, error) {
	row, existing, err := s.resolveStored(ctx, id)
	if err != nil {
		return types.DataConnectionPreview{}, err
	}
	if strings.TrimSpace(name) != "" {
		if len(name) > 255 {
			return types.DataConnectionPreview{}, apperrors.NewValidationError("name must be at most 255 characters")
		}
		row.Name = strings.TrimSpace(name)
	}
	if config != nil {
		merged := mergeConfig(existing, config)
		if err := validateConnectionInput(row.Name, row.DBType, merged); err != nil {
			return types.DataConnectionPreview{}, err
		}
		if err := testConnectorConfig(ctx, row.DBType, merged); err != nil {
			return types.DataConnectionPreview{}, mapConnectorError("test", err)
		}
		stored, err := encryptConfig(merged)
		if err != nil {
			return types.DataConnectionPreview{}, err
		}
		row.ConfigJSON = stored
		row.Fingerprint = fingerprintOf(row.DBType, merged)
		now := nowUTC()
		row.LastTestedAt = &now
		row.LastTestOK = true
		row.ErrorMessage = ""
		if row.Status == types.DataConnectionStatusError {
			row.Status = types.DataConnectionStatusActive
		}
	}
	if err := s.repo.Update(ctx, row); err != nil {
		return types.DataConnectionPreview{}, err
	}
	return s.toPreview(ctx, row), nil
}

// mergeConfig overlays partial updates: empty values keep the stored secret,
// non-empty values replace. Deletion of a key is not supported (set it to a
// new value or recreate the connection).
func mergeConfig(existing, patch map[string]string) map[string]string {
	merged := make(map[string]string, len(existing)+len(patch))
	for k, v := range existing {
		merged[k] = v
	}
	for k, v := range patch {
		if strings.TrimSpace(v) == "" {
			continue
		}
		merged[k] = v
	}
	return merged
}

func (s *dataConnectionService) Delete(ctx context.Context, id string) error {
	tenantID := types.MustTenantIDFromContext(ctx)
	if _, _, err := s.resolveStored(ctx, id); err != nil {
		return err
	}
	return s.repo.Delete(ctx, tenantID, id)
}

func (s *dataConnectionService) Test(ctx context.Context, dbType string, config map[string]string) error {
	if strings.TrimSpace(dbType) == "" || len(config) == 0 {
		return apperrors.NewValidationError("db_type and config are required")
	}
	return mapConnectorError("test", testConnectorConfig(ctx, dbType, config))
}

func (s *dataConnectionService) ConnectorTypes(ctx context.Context) ([]types.ConnectorType, error) {
	_ = ctx
	data, status, err := newConnectorClient().do(context.Background(), "GET", "/connectors/types", nil, nil)
	if err != nil {
		return nil, mapConnectorError("types", err)
	}
	if status != 200 {
		return nil, mapConnectorError("types", &connectorUpstreamError{status: status, message: stringsTrim(string(data), 500)})
	}
	var out []types.ConnectorType
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *dataConnectionService) Tree(ctx context.Context, id, database string) (map[string]any, error) {
	row, cfg, err := s.resolveStored(ctx, id)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("type", row.DBType)
	for k, v := range cfg {
		q.Set(k, v)
	}
	if database != "" {
		q.Set("database", database)
	}
	data, status, err := newConnectorClient().do(ctx, "GET", "/connectors/metadata/tree", q, nil)
	if err != nil {
		return nil, mapConnectorError("tree", err)
	}
	if status != 200 {
		return nil, mapConnectorError("tree", &connectorUpstreamError{status: status, message: stringsTrim(string(data), 500)})
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *dataConnectionService) Tables(ctx context.Context, id, database, schema string) ([]map[string]any, error) {
	row, cfg, err := s.resolveStored(ctx, id)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("type", row.DBType)
	for k, v := range cfg {
		q.Set(k, v)
	}
	if database != "" {
		q.Set("database", database)
	}
	if schema != "" {
		q.Set("schema", schema)
	}
	data, status, err := newConnectorClient().do(ctx, "GET", "/connectors/metadata/tables", q, nil)
	if err != nil {
		return nil, mapConnectorError("tables", err)
	}
	if status != 200 {
		return nil, mapConnectorError("tables", &connectorUpstreamError{status: status, message: stringsTrim(string(data), 500)})
	}
	var out struct {
		Tables []map[string]any `json:"tables"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out.Tables == nil {
		return []map[string]any{}, nil
	}
	return out.Tables, nil
}

func (s *dataConnectionService) TablePreview(ctx context.Context, id, database, schema, table string, limit int) (*types.ConnectorTablePreview, error) {
	if strings.TrimSpace(table) == "" {
		return nil, apperrors.NewValidationError("table is required")
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 200 {
		limit = 200
	}
	row, cfg, err := s.resolveStored(ctx, id)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("type", row.DBType)
	for k, v := range cfg {
		q.Set(k, v)
	}
	if database != "" {
		q.Set("database", database)
	}
	if schema != "" {
		q.Set("schema", schema)
	}
	q.Set("table", table)
	q.Set("limit", itoa(limit))
	data, status, err := newConnectorClient().do(ctx, "GET", "/connectors/metadata/table_preview", q, nil)
	if err != nil {
		return nil, mapConnectorError("preview", err)
	}
	if status != 200 {
		return nil, mapConnectorError("preview", &connectorUpstreamError{status: status, message: stringsTrim(string(data), 500)})
	}
	return decodePreview(data)
}

func (s *dataConnectionService) Execute(ctx context.Context, id, sql string, maxRows int) (*types.ConnectorTablePreview, error) {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" {
		return nil, apperrors.NewValidationError("sql is required")
	}
	upper := strings.ToUpper(trimmed)
	if !(strings.HasPrefix(upper, "SELECT") || strings.HasPrefix(upper, "WITH") ||
		strings.HasPrefix(upper, "DESCRIBE") || strings.HasPrefix(upper, "SHOW")) {
		return nil, apperrors.NewValidationError("only read-only SELECT/WITH queries are allowed")
	}
	if maxRows <= 0 {
		maxRows = 200
	}
	if maxRows > 5000 {
		maxRows = 5000
	}
	row, cfg, err := s.resolveStored(ctx, id)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"type":       row.DBType,
		"parameters": cfg,
		"sql":        trimmed,
		"max_rows":   maxRows,
	}
	data, status, err := newConnectorClient().do(ctx, "POST", "/connectors/execute", nil, body)
	if err != nil {
		return nil, mapConnectorError("execute", err)
	}
	if status != 200 {
		return nil, mapConnectorError("execute", &connectorUpstreamError{status: status, message: stringsTrim(string(data), 500)})
	}
	return decodePreview(data)
}

// decodePreview maps the connector row/column response onto typed maps for
// the UI table renderer.
func decodePreview(data []byte) (*types.ConnectorTablePreview, error) {
	var raw struct {
		Columns     []string         `json:"columns"`
		ColumnTypes []string         `json:"column_types"`
		Rows        [][]any          `json:"rows"`
		RowCount    int              `json:"row_count"`
		Stats       map[string]int64 `json:"stats"`
		Truncated   bool             `json:"truncated"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(raw.Rows))
	for _, r := range raw.Rows {
		m := make(map[string]any, len(raw.Columns))
		for i, col := range raw.Columns {
			if i < len(r) {
				m[col] = r[i]
			} else {
				m[col] = nil
			}
		}
		rows = append(rows, m)
	}
	return &types.ConnectorTablePreview{
		Columns:     raw.Columns,
		ColumnTypes: raw.ColumnTypes,
		Rows:        rows,
		RowCount:    raw.RowCount,
		Stats:       raw.Stats,
		Truncated:   raw.Truncated,
	}, nil
}

func testConnectorConfig(ctx context.Context, dbType string, config map[string]string) error {
	body := map[string]any{"type": dbType, "parameters": config}
	data, status, err := newConnectorClient().do(ctx, "POST", "/connectors/test", nil, body)
	if err != nil {
		return err
	}
	if status != 200 {
		return &connectorUpstreamError{status: status, message: stringsTrim(string(data), 500)}
	}
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return err
	}
	if !out.OK {
		msg := out.Error
		if msg == "" {
			msg = "connection test failed"
		}
		return &connectorUpstreamError{status: 400, message: msg}
	}
	return nil
}
