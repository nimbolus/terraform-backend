package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTLSEnabled(t *testing.T) {
	for _, tc := range []struct {
		name, key, cert string
		want            bool
		wantErr         bool
	}{
		{name: "none"},
		{name: "both", key: "tls.key", cert: "tls.crt", want: true},
		{name: "key only", key: "tls.key", wantErr: true},
		{name: "cert only", cert: "tls.crt", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tlsEnabled(tc.key, tc.cert)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
