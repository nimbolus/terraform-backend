package redis_test

import (
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	"github.com/nimbolus/terraform-backend/pkg/client/redis"
)

func TestNewPool_MissingPasswordFile(t *testing.T) {
	t.Setenv("REDIS_PASSWORD_FILE", filepath.Join(t.TempDir(), "missing"))

	viper.AutomaticEnv()

	_, err := redis.NewPool()
	require.ErrorContains(t, err, "getting redis password")
}
