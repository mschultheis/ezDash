package auth

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/mschultheis/ezdash/internal/metrics"
	. "github.com/mschultheis/ezdash/internal/testutil"
)

func TestLoginFailureMetric(t *testing.T) {
	h := authMux(loginFixture(t))
	const ip = "9.9.9.9:1"
	inv := metrics.Value("ezdash_login_failures_total", "invalid_credentials")
	rl := metrics.Value("ezdash_login_failures_total", "rate_limited")
	for i := range 5 {
		Eq(t, login(h, ip, "admin", fmt.Sprint("wrong", i)).Code, 401)
	}
	Eq(t, login(h, ip, "admin", "wrong").Code, 429)
	Eq(t, metrics.Value("ezdash_login_failures_total", "invalid_credentials")-inv, 5.0)
	Eq(t, metrics.Value("ezdash_login_failures_total", "rate_limited")-rl, 1.0)
}

func TestKioskFailureMetric(t *testing.T) {
	f, _ := kioskFixture(t)
	m := http.NewServeMux()
	m.Handle("POST /api/kiosk/session", f.svc.KioskSessionHandler())
	const ip = "9.9.9.10:1"
	inv := metrics.Value("ezdash_login_failures_total", "kiosk_invalid")
	rl := metrics.Value("ezdash_login_failures_total", "rate_limited")
	for range 5 {
		Eq(t, do(m, "POST", "/api/kiosk/session", ip, `{"token":"nope"}`, nil).Code, 401)
	}
	Eq(t, do(m, "POST", "/api/kiosk/session", ip, `{"token":"nope"}`, nil).Code, 429)
	Eq(t, metrics.Value("ezdash_login_failures_total", "kiosk_invalid")-inv, 5.0)
	Eq(t, metrics.Value("ezdash_login_failures_total", "rate_limited")-rl, 1.0)
}
