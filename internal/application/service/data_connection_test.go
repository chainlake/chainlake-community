package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncryptDecryptConfigRoundTrip(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", "0123456789abcdef0123456789abcdef")
	cfg := map[string]string{"host": "db", "port": "5432", "password": "s3cret"}
	stored, err := encryptConfig(cfg)
	require.NoError(t, err)
	require.NotContains(t, string(stored), "s3cret")

	back, err := decryptConfig(stored)
	require.NoError(t, err)
	assert.Equal(t, cfg, back)
}

func TestEncryptConfigWithoutKeyStoresPlaintext(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", "")
	cfg := map[string]string{"host": "db", "password": "s3cret"}
	stored, err := encryptConfig(cfg)
	require.NoError(t, err)
	var raw map[string]string
	require.NoError(t, json.Unmarshal(stored, &raw))
	assert.Equal(t, "s3cret", raw["password"])

	back, err := decryptConfig(stored)
	require.NoError(t, err)
	assert.Equal(t, cfg, back)
}

func TestMergeConfigKeepsSecretsOnEmptyPatch(t *testing.T) {
	existing := map[string]string{"host": "db", "password": "s3cret"}
	merged := mergeConfig(existing, map[string]string{"host": "db2", "password": ""})
	assert.Equal(t, "db2", merged["host"])
	assert.Equal(t, "s3cret", merged["password"])

	merged = mergeConfig(existing, map[string]string{"password": "new"})
	assert.Equal(t, "new", merged["password"])
	// Caller map must not be mutated by encryption.
	assert.Equal(t, "s3cret", existing["password"])
}

func TestValidateConnectionInput(t *testing.T) {
	assert.NoError(t, validateConnectionInput("prod", "postgresql", map[string]string{"host": "h"}))
	assert.Error(t, validateConnectionInput("", "postgresql", map[string]string{"host": "h"}))
	assert.Error(t, validateConnectionInput("prod", "", map[string]string{"host": "h"}))
	assert.Error(t, validateConnectionInput("prod", "postgresql", nil))
}

func TestFingerprintIgnoresSecrets(t *testing.T) {
	a := fingerprintOf("PostgreSQL", map[string]string{"host": "db", "password": "one"})
	b := fingerprintOf("postgresql", map[string]string{"host": "db", "password": "two"})
	c := fingerprintOf("postgresql", map[string]string{"host": "other", "password": "one"})
	assert.Equal(t, a, b)
	assert.NotEqual(t, a, c)
	assert.NotEmpty(t, a)
}

func TestDecodePreviewMapsRows(t *testing.T) {
	data := []byte(`{"columns":["a","b"],"column_types":["String","Int"],"rows":[["x",1],["y",null]],"row_count":2,"stats":{"rows_read":2},"truncated":false}`)
	out, err := decodePreview(data)
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, out.Columns)
	require.Len(t, out.Rows, 2)
	assert.Equal(t, "x", out.Rows[0]["a"])
	assert.Equal(t, nil, out.Rows[1]["b"])
	assert.False(t, out.Truncated)
}

func TestPreviewStripsSecrets(t *testing.T) {
	row := &types.DataConnection{
		ID: "c1", Name: "prod", DBType: "postgresql",
		ConfigJSON: types.JSON(`{"host":"db","password":"s3cret"}`),
	}
	got := row.Preview(map[string]string{"host": "db", "password": "s3cret", "port": "5432"})
	assert.Equal(t, "db", got.ConfigPreview["host"])
	assert.Equal(t, "5432", got.ConfigPreview["port"])
	_, hasSecret := got.ConfigPreview["password"]
	assert.False(t, hasSecret)
}

func TestConnectorClientSendsToken(t *testing.T) {
	var gotToken, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Internal-Token")
		gotPath = r.URL.Path
		w.Write([]byte(`{"databases":[]}`))
	}))
	defer srv.Close()

	t.Setenv("CONNECTOR_ORIGIN", srv.URL)
	t.Setenv("CONNECTOR_INTERNAL_TOKEN", "tok123")
	c := newConnectorClient()
	data, status, err := c.do(context.Background(), "GET", "/connectors/metadata/databases", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, "tok123", gotToken)
	assert.Equal(t, "/connectors/metadata/databases", gotPath)
	assert.JSONEq(t, `{"databases":[]}`, string(data))
}

func TestTestConnectorConfigRejectsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":false,"error":"auth failed"}`))
	}))
	defer srv.Close()
	t.Setenv("CONNECTOR_ORIGIN", srv.URL)
	err := testConnectorConfig(context.Background(), "postgresql", map[string]string{"host": "h"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "auth failed")
}

func TestExecuteRejectsWriteStatements(t *testing.T) {
	svc := &dataConnectionService{}
	_, err := svc.Execute(context.Background(), "id", "DROP TABLE t", 10)
	require.Error(t, err)
	_, err = svc.Execute(context.Background(), "id", "INSERT INTO t VALUES (1)", 10)
	require.Error(t, err)
}

func TestTablePreviewRequiresTable(t *testing.T) {
	// Fails on validation before touching tenant context or storage.
	svc := &dataConnectionService{}
	_, err := svc.TablePreview(context.Background(), "id", "", "", "", 10)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "table is required")
}

func TestConnectorTypesAcceptNumericDefaults(t *testing.T) {
	// Regression: connector param schemas carry numeric defaults (e.g. port
	// 5432); the Go type must accept them alongside strings, and privacy
	// tags must survive for secret masking.
	payload := []byte(`[{"name":"postgresql","label":"PostgreSQL","parameters":[
		{"name":"host","type":"string","label":"Host","required":true,"default":"127.0.0.1"},
		{"name":"port","type":"int","label":"Port","required":true,"default":5432},
		{"name":"password","type":"string","label":"Password","required":true,"default":"","tags":["privacy"]}
	],"supports_schemas":true,"supports_catalogs":false}]`)
	var out []types.ConnectorType
	require.NoError(t, json.Unmarshal(payload, &out))
	require.Len(t, out, 1)
	require.Len(t, out[0].Parameters, 3)
	assert.Equal(t, "127.0.0.1", out[0].Parameters[0].Default)
	assert.Equal(t, float64(5432), out[0].Parameters[1].Default)
	assert.Equal(t, []string{"privacy"}, out[0].Parameters[2].Tags)
}
