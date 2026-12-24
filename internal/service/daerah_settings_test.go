package service

import (
	"testing"

	"kitadutazakat/internal/model"
)

func TestCalculateRewardForDaerah_ChecklistAndThreshold(t *testing.T) {
	visible := []string{
		"Zakat Fitrah",
		"Zakat Maal/Zakat Profesi",
		"Fidyah",
		"Infak Sedekah",
		"Infak Terikat Daerah",
		"Infak Palestina",
	}

	perJenis := map[string]int64{
		"Zakat Fitrah":             3000000,
		"Zakat Maal/Zakat Profesi": 4000000,
		"Infak Sedekah":            2000000,
		"Infak Palestina":          5000000,
	}

	daerahMap := map[string]model.DaerahSettingInternal{
		"Kota Tangerang": {
			Daerah:           "Kota Tangerang",
			RewardMinNominal: 6000000,
			RewardPersen:     10,
			RewardJenisList:  []string{"Zakat Fitrah", "Zakat Maal/Zakat Profesi"},
		},
		"Cilegon": {
			Daerah:           "Cilegon",
			RewardMinNominal: 8000000,
			RewardPersen:     5,
			RewardJenisList:  []string{"Zakat Fitrah", "Infak Sedekah"},
		},
	}

	globalCfg := model.RewardSplitConfig{
		RewardMinNominal: 5000000,
		RewardPersen:     5,
		VisibleJenis:     visible,
	}

	// Kota Tangerang: Zakat Fitrah (3jt) + Zakat Maal (4jt) = 7jt >= 6jt -> eligible, 10% = 700.000
	rwTng := CalculateRewardForDaerah(perJenis, visible, daerahMap, "Kota Tangerang", globalCfg)
	if !rwTng.Eligible {
		t.Fatalf("expected Kota Tangerang eligible, got false")
	}
	if rwTng.NominalDasarReward != 7000000 {
		t.Fatalf("expected NominalDasarReward 7000000, got %d", rwTng.NominalDasarReward)
	}
	if rwTng.EstimasiReward != 700000 {
		t.Fatalf("expected EstimasiReward 700000, got %d", rwTng.EstimasiReward)
	}
	if len(rwTng.JenisIncluded) != 2 {
		t.Fatalf("expected 2 included jenis, got %v", rwTng.JenisIncluded)
	}

	// Cilegon: Zakat Fitrah (3jt) + Infak Sedekah (2jt) = 5jt < 8jt -> not eligible, kurang 3jt
	rwClg := CalculateRewardForDaerah(perJenis, visible, daerahMap, "Cilegon", globalCfg)
	if rwClg.Eligible {
		t.Fatalf("expected Cilegon not eligible, got true")
	}
	if rwClg.NominalDasarReward != 5000000 {
		t.Fatalf("expected NominalDasarReward 5000000, got %d", rwClg.NominalDasarReward)
	}
	if rwClg.KurangMinimum != 3000000 {
		t.Fatalf("expected KurangMinimum 3000000, got %d", rwClg.KurangMinimum)
	}
}

func TestResolveOrgIdentityForDaerah_OverrideFallbackAndScope(t *testing.T) {
	globalCfg := model.WaConfig{
		NamaOrganisasi:    "LAZ MITRA PROVINSI",
		NamaKetua:         "Ketua Provinsi",
		IdOrganisasiTetap: "ORG-BANTEN",
		UrlPortal:         "https://kitaduta.lazmitra.my.id",
	}

	daerahMap := map[string]model.DaerahSettingInternal{
		"Kota Tangerang": {
			Daerah:            "Kota Tangerang",
			NamaOrganisasi:    "LAZ MITRA TANGERANG",
			NamaKetua:         "Ketua Tangerang",
			IdOrganisasiTetap: "ORG-TNG",
			UrlPortal:         "https://tng.lazmitra.my.id",
		},
		"Cilegon": {
			Daerah:            "Cilegon",
			NamaOrganisasi:    "LAZ MITRA CILEGON",
			NamaKetua:         "", // fallback to global
			IdOrganisasiTetap: "ORG-CLG",
			UrlPortal:         "", // fallback to global
		},
		"Wilayah Banten": {
			Daerah:            "Wilayah Banten",
			NamaOrganisasi:    "SHOULD-NOT-OVERRIDE",
			NamaKetua:         "SHOULD-NOT-OVERRIDE",
			IdOrganisasiTetap: "ORG-WIL-IGNORED",
			UrlPortal:         "https://ignored.example.com",
		},
	}

	// 1. Full override for 8 Kab/Kota
	tng := ResolveOrgIdentityForDaerah(globalCfg, daerahMap, "Kota Tangerang")
	if tng.NamaOrganisasi != "LAZ MITRA TANGERANG" || tng.NamaKetua != "Ketua Tangerang" ||
		tng.IdOrganisasiTetap != "ORG-TNG" || tng.UrlPortal != "https://tng.lazmitra.my.id" {
		t.Fatalf("unexpected Kota Tangerang org identity: %+v", tng)
	}

	// 2. Partial override with automatic fallback to global
	clg := ResolveOrgIdentityForDaerah(globalCfg, daerahMap, "cilegon")
	if clg.NamaOrganisasi != "LAZ MITRA CILEGON" || clg.NamaKetua != "Ketua Provinsi" ||
		clg.IdOrganisasiTetap != "ORG-CLG" || clg.UrlPortal != "https://kitaduta.lazmitra.my.id" {
		t.Fatalf("unexpected Cilegon org identity: %+v", clg)
	}

	// 3. Unconfigured Kab/Kota falls back completely to global
	lbk := ResolveOrgIdentityForDaerah(globalCfg, daerahMap, "Lebak")
	if lbk.NamaOrganisasi != "LAZ MITRA PROVINSI" || lbk.NamaKetua != "Ketua Provinsi" ||
		lbk.IdOrganisasiTetap != "ORG-BANTEN" || lbk.UrlPortal != "https://kitaduta.lazmitra.my.id" {
		t.Fatalf("unexpected Lebak org identity: %+v", lbk)
	}

	// 4. Wilayah Banten must ALWAYS use global (scope is 8 Kab/Kota only)
	wil := ResolveOrgIdentityForDaerah(globalCfg, daerahMap, "Wilayah Banten")
	if wil.NamaOrganisasi != "LAZ MITRA PROVINSI" || wil.NamaKetua != "Ketua Provinsi" ||
		wil.IdOrganisasiTetap != "ORG-BANTEN" || wil.UrlPortal != "https://kitaduta.lazmitra.my.id" {
		t.Fatalf("expected Wilayah Banten to always fallback to global, got %+v", wil)
	}
}
