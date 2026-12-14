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
