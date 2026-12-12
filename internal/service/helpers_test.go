package service

import "testing"

func TestCalculateRewardDuta(t *testing.T) {
	r1 := CalculateRewardDuta(4000000, 5000000, 5)
	if r1.Eligible || r1.EstimasiReward != 0 || r1.KurangMinimum != 1000000 {
		t.Fatalf("unexpected reward below min: %+v", r1)
	}

	r2 := CalculateRewardDuta(10000000, 5000000, 5)
	if !r2.Eligible || r2.EstimasiReward != 500000 || r2.KurangMinimum != 0 {
		t.Fatalf("unexpected reward above min: %+v", r2)
	}
}

func TestCalculatePembagianPerJenis(t *testing.T) {
	global := NewZeroPerJenis()
	global["Zakat Fitrah"] = 1000000
	global["Infak Sedekah"] = 2000000

	res := CalculatePembagianPerJenis(global, DefaultPembagianAkad())
	if res.Ringkasan.TotalDana != 3000000 {
		t.Fatalf("expected totalDana 3000000, got %d", res.Ringkasan.TotalDana)
	}
	// Zakat Fitrah: 12.5% = 125k, Infak Sedekah: 20% = 400k -> LAZ total 525k
	if res.Ringkasan.TotalLaz != 525000 {
		t.Fatalf("expected totalLaz 525000, got %d", res.Ringkasan.TotalLaz)
	}
}

func TestFormatRupiah(t *testing.T) {
	if got := FormatRupiah(5000000); got != "Rp 5.000.000" {
		t.Fatalf("expected Rp 5.000.000, got %s", got)
	}
}
