package internal_test

import (
	"os"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	"github.com/nimbolus/terraform-backend/internal"
)

func TestSecretEnvOrFile(t *testing.T) {
	viper.AutomaticEnv()

	t.Setenv("ENV_SECRET", "V3ry5ecr3t")

	connStr, err := internal.SecretEnvOrFile("env_secret", "env_secret_file")
	require.NoError(t, err)
	require.Equal(t, "V3ry5ecr3t", connStr)

	tmpFile, err := os.CreateTemp(os.TempDir(), "terraform-backend-test-secret-env-file")
	require.NoError(t, err)
	defer func() { _ = os.Remove(tmpFile.Name()) }()

	_, err = tmpFile.WriteString("V3ry5ecr3tFr0mF1l3")
	require.NoError(t, err)

	t.Setenv("ENV_SECRET_FILE", tmpFile.Name())

	connStr, err = internal.SecretEnvOrFile("env_secret", "env_secret_file")
	require.NoError(t, err)
	require.Equal(t, "V3ry5ecr3tFr0mF1l3", connStr)

	for content, expected := range map[string]string{
		"secret\n":     "secret",
		"secret\r\n":   "secret",
		"secret\n\n":   "secret",
		" secret \n":   " secret ",
		"sec\nret\n":   "sec\nret",
		"\nsecret\t\n": "\nsecret\t",
	} {
		require.NoError(t, os.WriteFile(tmpFile.Name(), []byte(content), 0o600))

		secret, err := internal.SecretEnvOrFile("env_secret", "env_secret_file")
		require.NoError(t, err)
		require.Equal(t, expected, secret, "only trailing newlines must be removed from %q", content)
	}
}
