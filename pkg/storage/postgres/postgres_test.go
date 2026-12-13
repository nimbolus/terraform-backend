package postgres

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nimbolus/terraform-backend/pkg/client/postgres/postgrestest"
	"github.com/nimbolus/terraform-backend/pkg/storage/util"
)

func TestStorage(t *testing.T) {
	s, err := NewPostgresStorage(postgrestest.NewIfIntegrationTest(t), "states")
	require.NoError(t, err)

	util.StorageTest(t, s)
}

// TestDeleteStateReleasesConnection checks that DeleteState returns its connection to the pool.
func TestDeleteStateReleasesConnection(t *testing.T) {
	db := postgrestest.NewIfIntegrationTest(t)
	s, err := NewPostgresStorage(db, "states")
	require.NoError(t, err)

	db.SetMaxOpenConns(1)

	for range 5 {
		require.NoError(t, s.DeleteState("does-not-exist"))
	}
	require.Equal(t, 0, db.Stats().InUse)
}
