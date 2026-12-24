package service

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

const (
	DaerahWilayahBanten  = "Wilayah Banten"
	DaerahBelumDipetakan = "BELUM_DIPETAKAN"
)

var DaftarDaerah = []string{
	"Kota Tangerang",
	"Tangerang Selatan",
	"Kab. Tangerang",
	"Cilegon",
	"Kota Serang",
	"Kab. Serang",
	"Pandeglang",
	"Lebak",
}

func IsWilayahBantenAlias(input string) bool {
	s := strings.ToLower(strings.TrimSpace(input))
	return s == "wilayah banten" || s == "banten" || s == "provinsi banten" || s == "wilayah"
}

func CanonicalDaerah(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	if s == "" {
		return ""
	}
	for _, d := range DaftarDaerah {
		if strings.ToLower(d) == s {
			return d
		}
	}
	switch {
	case strings.Contains(s, "tangsel") || strings.Contains(s, "tangerang selatan"):
		return "Tangerang Selatan"
	case strings.Contains(s, "kab") && strings.Contains(s, "tangerang"):
		return "Kab. Tangerang"
	case strings.Contains(s, "tangerang"):
		return "Kota Tangerang"
	case strings.Contains(s, "cilegon"):
		return "Cilegon"
	case strings.Contains(s, "kab") && strings.Contains(s, "serang"):
		return "Kab. Serang"
	case strings.Contains(s, "serang"):
		return "Kota Serang"
	case strings.Contains(s, "pandeglang"):
		return "Pandeglang"
	case strings.Contains(s, "lebak"):
		return "Lebak"
	default:
		return ""
	}
}

var DaftarLK = []string{"SPM", "ADARA", "MDR"}

func CanonicalLK(input string) string {
	s := strings.ToUpper(strings.TrimSpace(input))
	switch s {
	case "SPM", "LK-02", "LK02":
		return "SPM"
	case "ADARA", "ADARA RELIEF", "ADARA RELIEF INTERNATIONAL", "LK-01", "LK01":
		return "ADARA"
	case "MDR", "MANDIRI", "MANDIRI (LK)", "LM-01", "LM01":
		return "MDR"
	default:
		return ""
	}
}

func IsLKName(input string) bool {
	return CanonicalLK(input) != ""
}

func NewZeroPerLK() map[string]int64 {
	m := make(map[string]int64, len(DaftarLK))
	for _, lk := range DaftarLK {
		m[lk] = 0
	}
	return m
}

var DaftarJenisPenghimpunan = []string{
	"Zakat Fitrah",
	"Zakat Maal/Zakat Profesi",
	"Fidyah",
	"Infak Sedekah",
	"Infak Terikat Daerah",
	"Infak Palestina",
}

func DefaultPembagianAkad() map[string]model.SplitAkad {
	return map[string]model.SplitAkad{
		"Zakat Fitrah":             {Laz: 12.5, Daerah: 50, Wilayah: 37.5},
		"Zakat Maal/Zakat Profesi": {Laz: 12.5, Daerah: 50, Wilayah: 37.5},
		"Fidyah":                   {Laz: 12.5, Daerah: 50, Wilayah: 37.5},
		"Infak Sedekah":            {Laz: 20, Daerah: 50, Wilayah: 30},
		"Infak Terikat Daerah":     {Laz: 10, Daerah: 70, Wilayah: 20},
		"Infak Palestina":          {Laz: 15, Daerah: 35, Wilayah: 50},
	}
}

const (
	DefaultTplCapaian = "Assalamu'alaikum *{nama}*,\n\n" +
		"Berikut pembaruan capaian penghimpunan zakat Anda per *{tanggal}*:\n\n" +
		"🏛️ Mitra Lembaga: *{lembaga}*\n" +
		"🆔 ID Duta: *{id_duta}*\n" +
		"💰 Total Terkumpul: *{terkumpul}*\n" +
		"🎯 Target Pribadi: {target} (*{persen}%*)\n" +
		"⏳ Sisa Target: {sisa}\n" +
		"{info_reward}\n" +
		"📌 *Rincian Per Jenis Penghimpunan:*\n" +
		"{rincian_akad}\n\n" +
		"📊 *Total Penghimpunan Kolektif Organisasi:* {total_global}\n\n" +
		"Cek detail & E-Piagam di Portal Duta Zakat:\n" +
		"{url_portal}\n\n" +
		"_Jazakumullahu khairan katsiran atas ikhtiar dakwah dan penghimpunannya._"

	DefaultTplAktivasi = "Assalamu'alaikum *{nama}*,\n\n" +
		"Selamat! Pendaftaran Anda sebagai *Duta Zakat* telah diverifikasi dan disetujui.\n\n" +
		"📋 *Detail Akun & Penugasan:*\n" +
		"• ID Organisasi: *{id_org}*\n" +
		"• Mitra Lembaga: *{lembaga}*\n" +
		"• ID Duta Lembaga: *{id_duta}*\n" +
		"• Target Penghimpunan: *{target}*\n\n" +
		"Silakan login menggunakan Nomor WhatsApp dan PIN yang Anda daftarkan melalui tautan berikut:\n" +
		"{url_portal}"

	DefaultTplAkun = "Assalamu'alaikum *{nama}*,\n\n" +
		"Berikut informasi akun login *Portal Duta Zakat* Anda:\n\n" +
		"📱 *No. WhatsApp Login:* {no_wa}\n" +
		"🏛️ *Mitra Lembaga:* {lembaga}\n" +
		"🆔 *ID Duta Lembaga:* {id_duta}\n" +
		"📌 *ID Organisasi:* {id_org}\n" +
		"🎯 *Target Pribadi:* {target}\n" +
		"🔑 *Catatan PIN:* Gunakan PIN yang Anda daftarkan (atau fitur Lupa PIN jika lupa)\n\n" +
		"Silakan akses portal melalui tautan berikut:\n" +
		"{url_portal}"
)

func NewZeroPerJenis() map[string]int64 {
	m := make(map[string]int64, len(DaftarJenisPenghimpunan))
	for _, j := range DaftarJenisPenghimpunan {
		m[j] = 0
	}
	return m
}

func CanonicalJenis(input string) (string, bool) {
	in := strings.ToLower(strings.TrimSpace(input))
	for _, j := range DaftarJenisPenghimpunan {
		if strings.ToLower(j) == in {
			return j, true
		}
	}
	return "", false
}

// NormalizeJenisFromProgram maps canonical 6 akad names or lazmitra program_id aliases
// to (programID, jenisKanonik, ok).
func NormalizeJenisFromProgram(input string) (string, string, bool) {
	s := strings.ToLower(strings.TrimSpace(input))
	if s == "" {
		return "", "", false
	}
	switch {
	case s == "zakat fitrah" || s == "fitrah" || s == "zakat_fitrah":
		return "zakat_fitrah", "Zakat Fitrah", true
	case s == "zakat maal/zakat profesi" || s == "maal" || s == "profesi" || s == "zakat_maal" || s == "zakat maal" || s == "zakat profesi":
		return "zakat_maal", "Zakat Maal/Zakat Profesi", true
	case s == "fidyah":
		return "fidyah", "Fidyah", true
	case s == "infak sedekah" || s == "sedekah" || s == "infak_sedekah" || s == "infak":
		return "infak_sedekah", "Infak Sedekah", true
	case s == "infak terikat daerah" || s == "infak_terikat" || s == "infak_terikat_daerah" || s == "infak terikat":
		return "infak_terikat_daerah", "Infak Terikat Daerah", true
	case s == "infak palestina" || s == "infak_palestina" || s == "palestina" || s == "dunia_islam" || s == "bantuan dunia islam":
		return "infak_palestina", "Infak Palestina", true
	default:
		return "", "", false
	}
}

func FormatRupiah(angka int64) string {
	neg := angka < 0
	if neg {
		angka = -angka
	}
	s := fmt.Sprintf("%d", angka)
	n := len(s)
	if n <= 3 {
		if neg {
			return "Rp -" + s
		}
		return "Rp " + s
	}
	var b strings.Builder
	rem := n % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if n > rem {
			b.WriteByte('.')
		}
	}
	for i := rem; i < n; i += 3 {
		if i > rem {
			b.WriteByte('.')
		}
		b.WriteString(s[i : i+3])
	}
	if neg {
		return "Rp -" + b.String()
	}
	return "Rp " + b.String()
}

func RenderWaTemplate(templateStr string, vars map[string]string) string {
	out := templateStr
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

func CalculateRewardDuta(terkumpul int64, minSyarat int64, persen float64) model.RewardInfo {
	eligible := terkumpul >= minSyarat && (minSyarat > 0 || terkumpul > 0)
	var estimasi int64
	if eligible {
		estimasi = int64(math.Round((float64(terkumpul) * persen) / 100.0))
	}
	kurang := minSyarat - terkumpul
	if kurang < 0 {
		kurang = 0
	}
	return model.RewardInfo{
		Eligible:       eligible,
		MinSyarat:      minSyarat,
		Persen:         persen,
		EstimasiReward: estimasi,
		KurangMinimum:  kurang,
	}
}

func CalculatePembagianPerJenis(globalPerJenis map[string]int64, pembagianAkad map[string]model.SplitAkad) model.PembagianHasil {
	return CalculatePembagianPerJenisList(DaftarJenisPenghimpunan, globalPerJenis, pembagianAkad)
}

func CalculatePembagianPerJenisList(jenisList []string, globalPerJenis map[string]int64, pembagianAkad map[string]model.SplitAkad) model.PembagianHasil {
	return CalculatePembagianPerJenisListWithLK(jenisList, globalPerJenis, nil, pembagianAkad)
}

// CalculatePembagianPerJenisListWithLK menghitung pembagian hasil per akad.
// Transaksi LK (ADARA, SPM, MDR) dikecualikan dari kolom/porsi LAZ (NominalLaz & TotalLaz)
// karena dananya masuk ke LK, bukan ke LAZ.
func CalculatePembagianPerJenisListWithLK(jenisList []string, globalPerJenis map[string]int64, lkPerJenis map[string]int64, pembagianAkad map[string]model.SplitAkad) model.PembagianHasil {
	perJenis := make(map[string]model.PembagianJenisItem, len(jenisList))
	var totalDana, totalLaz, totalDaerah, totalWilayah int64

	for _, jenis := range jenisList {
		nom := globalPerJenis[jenis]
		var lkNom int64
		if lkPerJenis != nil {
			lkNom = lkPerJenis[jenis]
		}
		nonLkNom := nom - lkNom
		if nonLkNom < 0 {
			nonLkNom = 0
		}
		porsi := pembagianAkad[jenis]
		nomLaz := int64(math.Round((float64(nonLkNom) * float64(porsi.Laz)) / 100.0))
		nomDaerah := int64(math.Round((float64(nom) * float64(porsi.Daerah)) / 100.0))
		nomWilayah := int64(math.Round((float64(nom) * float64(porsi.Wilayah)) / 100.0))

		perJenis[jenis] = model.PembagianJenisItem{
			Jenis:          jenis,
			TotalNominal:   nom,
			PersenLaz:      float64(porsi.Laz),
			PersenDaerah:   float64(porsi.Daerah),
			PersenWilayah:  float64(porsi.Wilayah),
			NominalLaz:     nomLaz,
			NominalDaerah:  nomDaerah,
			NominalWilayah: nomWilayah,
		}
		totalDana += nom
		totalLaz += nomLaz
		totalDaerah += nomDaerah
		totalWilayah += nomWilayah
	}

	return model.PembagianHasil{
		PerJenis: perJenis,
		Ringkasan: model.PembagianRingkasan{
			TotalDana:    totalDana,
			TotalLaz:     totalLaz,
			TotalDaerah:  totalDaerah,
			TotalWilayah: totalWilayah,
		},
	}
}

func FormatPersenStr(terkumpul, target int64) any {
	if target <= 0 {
		return 0
	}
	p := (float64(terkumpul) / float64(target)) * 100.0
	if p > 100 {
		p = 100
	}
	return fmt.Sprintf("%.1f", p)
}

func FormatTanggalID(t time.Time) string {
	months := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return fmt.Sprintf("%02d %s %04d", t.Day(), months[t.Month()], t.Year())
}

func FormatTanggalShort(t time.Time) string {
	months := []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	return fmt.Sprintf("%02d %s %04d", t.Day(), months[t.Month()], t.Year())
}

func FormatDateDisplay(raw string) string {
	s := strings.TrimSpace(raw)
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return FormatTanggalShort(t)
	}
	return s
}

func DefaultMasterLembaga() []model.MasterLembagaItem {
	return []model.MasterLembagaItem{
		{Nama: "BAZNAS", Kategori: "Lembaga Zakat"},
		{Nama: "LAZ Harfa", Kategori: "Lembaga Zakat"},
		{Nama: "Dompet Dhuafa Banten", Kategori: "Lembaga Zakat"},
		{Nama: "Yatim Mandiri", Kategori: "Lembaga Zakat"},
		{Nama: "Human Initiative", Kategori: "Lembaga Kemanusiaan"},
	}
}

func NormalizeMasterLembagaList(raw any) []model.MasterLembagaItem {
	var arr []any
	switch v := raw.(type) {
	case []model.MasterLembagaItem:
		arr = make([]any, 0, len(v))
		for _, it := range v {
			arr = append(arr, map[string]any{"nama": it.Nama, "kategori": it.Kategori})
		}
	case []any:
		arr = v
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return DefaultMasterLembaga()
		}
		if err := json.Unmarshal([]byte(trimmed), &arr); err != nil {
			return DefaultMasterLembaga()
		}
	default:
		return DefaultMasterLembaga()
	}

	seen := make(map[string]bool)
	result := make([]model.MasterLembagaItem, 0, len(arr))
	for _, el := range arr {
		nama := ""
		kategori := "Lembaga Zakat"
		switch item := el.(type) {
		case string:
			nama = security.SanitizeText(item, 100)
		case map[string]any:
			if n, ok := item["nama"].(string); ok {
				nama = security.SanitizeText(n, 100)
			}
			if k, ok := item["kategori"].(string); ok && strings.Contains(strings.ToLower(k), "kemanusiaan") {
				kategori = "Lembaga Kemanusiaan"
			}
		}
		if nama == "" {
			continue
		}
		low := strings.ToLower(nama)
		if seen[low] {
			continue
		}
		seen[low] = true
		result = append(result, model.MasterLembagaItem{Nama: nama, Kategori: kategori})
	}
	return result
}

func BuildRincianAkadText(pj map[string]int64) string {
	return BuildRincianAkadTextForList(DaftarJenisPenghimpunan, pj)
}

func BuildRincianAkadTextForList(jenisList []string, pj map[string]int64) string {
	if len(jenisList) == 0 {
		return "• (Belum ada jenis aktif)"
	}
	lines := make([]string, 0, len(jenisList))
	for _, j := range jenisList {
		lines = append(lines, fmt.Sprintf("• %s: %s", j, FormatRupiah(pj[j])))
	}
	return strings.Join(lines, "\n")
}
