package history_test

import (
	"github.com/mschultheis/ezdash/internal/engine"
	"github.com/mschultheis/ezdash/internal/history"
)

// The store is the engine's history backend.
var _ engine.History = (*history.Store)(nil)
