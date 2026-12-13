package server

import (
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestTraceBody(t *testing.T) {
	level := log.GetLevel()
	t.Cleanup(func() {
		log.SetLevel(level)
		viper.Set("log_bodies", nil)
	})

	body := []byte(`{"secret":"s3cr3t"}`)

	log.SetLevel(log.DebugLevel)
	require.Empty(t, traceBody(body))

	log.SetLevel(log.TraceLevel)
	require.Equal(t, "<19 bytes redacted>", traceBody(body))

	viper.Set("log_bodies", true)
	require.Equal(t, string(body), traceBody(body))
}
