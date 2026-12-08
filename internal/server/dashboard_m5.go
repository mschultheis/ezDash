package server

import "github.com/mschultheis/ezdash/internal/config"

// M5 additions to the dashboard JSON.

type dMobile struct {
	W    int  `json:"w"`
	H    int  `json:"h"`
	Hide bool `json:"hide"`
}

type dKiosk struct {
	Pages         []string `json:"pages"`
	Interval      float64  `json:"interval"` // seconds
	Pause         float64  `json:"pause"`
	DetailTimeout float64  `json:"detailTimeout"`
	Rows          int      `json:"rows"`
}

type dSearch struct {
	URL string `json:"url"`
}

func mobileJSON(m *config.MobileOpts) *dMobile {
	if m == nil {
		return nil
	}
	return &dMobile{W: m.W, H: m.H, Hide: m.Hide}
}

func keywordsJSON(k []string) []string {
	if k == nil {
		return []string{}
	}
	return k
}

func kioskJSON(k config.Kiosk) dKiosk {
	pages := k.Pages
	if pages == nil {
		pages = []string{}
	}
	return dKiosk{Pages: pages, Interval: k.Interval.Seconds(), Pause: k.Pause.Seconds(),
		DetailTimeout: k.DetailTimeout.Seconds(), Rows: k.Rows}
}
