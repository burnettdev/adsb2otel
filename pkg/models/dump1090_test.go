package models

import (
	"encoding/json"
	"testing"
)

func TestDump1090Parse(t *testing.T) {
	input := `{"now":1767225600.5,"messages":10,"aircraft":[
		{"hex":"abc123","type":"adsb_icao","alt_baro":"ground","lat":51.47,"lon":0.0},
		{"hex":"def456","type":"mode_s","alt_baro":35000},
		{"hex":"fff000","type":"mlat","alt_baro":null}
	]}`
	var d Dump1090fa
	if err := json.Unmarshal([]byte(input), &d); err != nil {
		t.Fatal(err)
	}
	a := d.Aircraft
	if a[0].AltBaro != "ground" || a[1].AltBaro != "35000" || a[2].AltBaro != "" {
		t.Errorf("alt_baro = %q %q %q", a[0].AltBaro, a[1].AltBaro, a[2].AltBaro)
	}
	if a[0].Lon == nil || *a[0].Lon != 0 {
		t.Errorf("lon 0.0 should be present, got %v", a[0].Lon)
	}
	if a[1].Lat != nil || a[1].Lon != nil {
		t.Errorf("missing position should be nil")
	}
}
