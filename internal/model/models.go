package model

import (
	"encoding/json"
	"strconv"
	"strings"
)

// FlexFloat unmarshals both JSON numbers (5000000) and JSON strings ("5000000", "").
type FlexFloat float64

func (f *FlexFloat) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" || s == `""` {
		*f = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		str = strings.TrimSpace(str)
		if str == "" {
			*f = 0
			return nil
		}
		v, err := strconv.ParseFloat(str, 64)
		if err != nil {
			return err
		}
		*f = FlexFloat(v)
		return nil
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*f = FlexFloat(v)
	return nil
}

// FlexInt unmarshals both JSON numbers (12) and JSON strings ("12", "").
type FlexInt int64

func (i *FlexInt) UnmarshalJSON(b []byte) error {
	var ff FlexFloat
	if err := ff.UnmarshalJSON(b); err != nil {
		return err
	}
	*i = FlexInt(int64(ff))
	return nil
}

type SplitAkad struct {
	Laz     FlexFloat `json:"laz"`
	Daerah  FlexFloat `json:"daerah"`
	Wilayah FlexFloat `json:"wilayah"`
}

type JenisPenghimpunanItem struct {
	ID            int64     `json:"id"`
	ProgramId     string    `json:"programId"`
	Nama          string    `json:"nama"`
	Aliases       string    `json:"aliases"`
	Visible       bool      `json:"visible"`
	IsDefault     bool      `json:"isDefault"`
	PersenLaz     FlexFloat `json:"persenLaz"`
	PersenDaerah  FlexFloat `json:"persenDaerah"`
	PersenWilayah FlexFloat `json:"persenWilayah"`
	Urutan        int       `json:"urutan"`
}

type RewardInfo struct {
	Eligible           bool     `json:"eligible"`
	MinSyarat          int64    `json:"minSyarat"`
	Persen             float64  `json:"persen"`
	EstimasiReward     int64    `json:"estimasiReward"`
	KurangMinimum      int64    `json:"kurangMinimum"`
	NominalDasarReward int64    `json:"nominalDasarReward"`
	JenisIncluded      []string `json:"jenisIncluded"`
}

type PembagianJenisItem struct {
	Jenis          string  `json:"jenis"`
	TotalNominal   int64   `json:"totalNominal"`
	PersenLaz      float64 `json:"persenLaz"`
	PersenDaerah   float64 `json:"persenDaerah"`
	PersenWilayah  float64 `json:"persenWilayah"`
	NominalLaz     int64   `json:"nominalLaz"`
	NominalDaerah  int64   `json:"nominalDaerah"`
	NominalWilayah int64   `json:"nominalWilayah"`
}

type PembagianRingkasan struct {
	TotalDana    int64 `json:"totalDana"`
	TotalLaz     int64 `json:"totalLaz"`
	TotalDaerah  int64 `json:"totalDaerah"`
	TotalWilayah int64 `json:"totalWilayah"`
}

type PembagianHasil struct {
	PerJenis  map[string]PembagianJenisItem `json:"perJenis"`
	Ringkasan PembagianRingkasan            `json:"ringkasan"`
}

type MasterLembagaItem struct {
	Nama     string `json:"nama"`
	Kategori string `json:"kategori"`
}

type WaConfig struct {
	Provider          string              `json:"provider"`
	ApiKey            string              `json:"apiKey"`
	RestApiKey        string              `json:"restApiKey"`
	OutboundApiUrl    string              `json:"outboundApiUrl"`
	OutboundApiKey    string              `json:"outboundApiKey"`
	CustomEndpoint    string              `json:"customEndpoint"`
	UrlPortal         string              `json:"urlPortal"`
	NamaOrganisasi    string              `json:"namaOrganisasi"`
	NamaKetua         string              `json:"namaKetua"`
	IdOrganisasiTetap string              `json:"idOrganisasiTetap"`
	TplCapaian        string              `json:"tplCapaian"`
	TplAktivasi       string              `json:"tplAktivasi"`
	TplAkun           string              `json:"tplAkun"`
	MasterLembaga     []MasterLembagaItem `json:"masterLembaga"`
}

type RewardSplitConfig struct {
	RewardMinNominal int64                `json:"rewardMinNominal"`
	RewardPersen     float64              `json:"rewardPersen"`
	PembagianAkad    map[string]SplitAkad `json:"pembagianAkad"`
	VisibleJenis     []string             `json:"visibleJenis,omitempty"`
}

type ClientSettings struct {
	Provider          string               `json:"provider"`
	ApiKey            string               `json:"apiKey"`
	HasApiKey         bool                 `json:"hasApiKey"`
	RestApiKey        string               `json:"restApiKey"`
	HasRestApiKey     bool                 `json:"hasRestApiKey"`
	OutboundApiUrl    string               `json:"outboundApiUrl"`
	HasOutboundApiKey bool                 `json:"hasOutboundApiKey"`
	CustomEndpoint    string               `json:"customEndpoint"`
	UrlPortal         string               `json:"urlPortal"`
	NamaOrganisasi    string               `json:"namaOrganisasi"`
	NamaKetua         string               `json:"namaKetua"`
	IdOrganisasiTetap string               `json:"idOrganisasiTetap"`
	TplCapaian        string               `json:"tplCapaian"`
	TplAktivasi       string               `json:"tplAktivasi"`
	TplAkun           string               `json:"tplAkun"`
	RewardMinNominal  int64                `json:"rewardMinNominal"`
	RewardPersen      float64              `json:"rewardPersen"`
	PembagianAkad     map[string]SplitAkad `json:"pembagianAkad"`
	MasterLembaga     []MasterLembagaItem  `json:"masterLembaga"`
}

type DaerahSettingInternal struct {
	Daerah            string   `json:"daerah"`
	RewardMinNominal  int64    `json:"rewardMinNominal"`
	RewardPersen      float64  `json:"rewardPersen"`
	RewardJenisList   []string `json:"rewardJenisList"`
	OutboundApiUrl    string   `json:"outboundApiUrl"`
	OutboundApiKey    string   `json:"outboundApiKey"`
	OutboundAutoPush  bool     `json:"outboundAutoPush"`
	WaProvider        string   `json:"waProvider"`
	WaApiKey          string   `json:"waApiKey"`
	WaCustomEndpoint  string   `json:"waCustomEndpoint"`
	WaAktif           bool     `json:"waAktif"`
	WaTplCapaian      string   `json:"waTplCapaian"`
	WaTplAkun         string   `json:"waTplAkun"`
	NamaOrganisasi    string   `json:"namaOrganisasi"`
	NamaKetua         string   `json:"namaKetua"`
	IdOrganisasiTetap string   `json:"idOrganisasiTetap"`
	UrlPortal         string   `json:"urlPortal"`
}

type DaerahConfigClient struct {
	Daerah            string   `json:"daerah"`
	KabKota           string   `json:"kabKota"`
	RewardMinNominal  int64    `json:"rewardMinNominal"`
	RewardPersen      float64  `json:"rewardPersen"`
	RewardJenisList   []string `json:"rewardJenisList"`
	OutboundApiUrl    string   `json:"outboundApiUrl"`
	HasOutboundApiKey bool     `json:"hasOutboundApiKey"`
	OutboundAutoPush  bool     `json:"outboundAutoPush"`
	WaProvider        string   `json:"waProvider"`
	HasWaApiKey       bool     `json:"hasWaApiKey"`
	WaCustomEndpoint  string   `json:"waCustomEndpoint"`
	WaAktif           bool     `json:"waAktif"`
	WaTplCapaian      string   `json:"waTplCapaian"`
	WaTplAkun         string   `json:"waTplAkun"`
	NamaOrganisasi    string   `json:"namaOrganisasi"`
	NamaKetua         string   `json:"namaKetua"`
	IdOrganisasiTetap string   `json:"idOrganisasiTetap"`
	UrlPortal         string   `json:"urlPortal"`
}

type DaerahOrgIdentity struct {
	NamaOrganisasi    string
	NamaKetua         string
	IdOrganisasiTetap string
	UrlPortal         string
}

type OutboundSyncResult struct {
	Attempted       bool   `json:"attempted"`
	Success         bool   `json:"success"`
	StatusCode      int    `json:"statusCode,omitempty"`
	Message         string `json:"message"`
	TotalHakDaerah  int64  `json:"totalHakDaerah,omitempty"`
	JumlahTransaksi int    `json:"jumlahTransaksi,omitempty"`
}

type DaerahWaConfig struct {
	Daerah         string `json:"daerah"`
	Provider       string `json:"provider"`
	ApiKey         string `json:"apiKey"`
	HasApiKey      bool   `json:"hasApiKey"`
	CustomEndpoint string `json:"customEndpoint"`
	Aktif          bool   `json:"aktif"`
}

type TargetDaerahItem struct {
	Daerah         string `json:"daerah"`
	Kategori       string `json:"kategori"` // "khusus" | "non_khusus"
	TargetPerDuta  int64  `json:"targetPerDuta"`
	JumlahDuta     int    `json:"jumlahDuta"`
	TargetKolektif int64  `json:"targetKolektif"`
	Terkumpul      int64  `json:"terkumpul"`
	Persentase     any    `json:"persentase"`
	Urutan         int    `json:"urutan"`
}

type AdminMemberItem struct {
	RowIndex       int64            `json:"rowIndex"`
	IdOrg          string           `json:"idOrg"`
	Nama           string           `json:"nama"`
	NoWa           string           `json:"noWa"`
	Pin            string           `json:"pin"`
	Lembaga        string           `json:"lembaga"`
	IdDuta         string           `json:"idDuta"`
	Daerah         string           `json:"daerah"`
	Target         int64            `json:"target"`
	Terkumpul      int64            `json:"terkumpul"`
	EstimasiReward int64            `json:"estimasiReward"`
	RewardEligible bool             `json:"rewardEligible"`
	PerJenis       map[string]int64 `json:"perJenis"`
	PerLK          map[string]int64 `json:"perLK,omitempty"`
}

type LembagaDetail struct {
	RowIndex      int64  `json:"rowIndex"`
	Nama          string `json:"nama"`
	Daerah        string `json:"daerah"`
	Target        int64  `json:"target"`
	HasCustomCert bool   `json:"hasCustomCert"`
	Terkumpul     int64  `json:"terkumpul"`
	JumlahMember  int    `json:"jumlahMember"`
}

type PendingApplicant struct {
	RowIndex   int64  `json:"rowIndex"`
	Timestamp  string `json:"timestamp"`
	Nama       string `json:"nama"`
	NoWa       string `json:"noWa"`
	Lembaga    string `json:"lembaga"`
	Keterangan string `json:"keterangan"`
	FileUrl    string `json:"fileUrl"`
}

type AdminAccount struct {
	RowIndex  int64  `json:"rowIndex"`
	NoWa      string `json:"noWa"`
	Pin       string `json:"pin"`
	Nama      string `json:"nama"`
	AdminRole string `json:"adminRole"`
	Daerah    string `json:"daerah"`
}

type ImportBatchItem struct {
	BatchId      string `json:"batchId"`
	Lembaga      string `json:"lembaga"`
	Daerah       string `json:"daerah,omitempty"`
	Tanggal      string `json:"tanggal"`
	JumlahBaris  int    `json:"jumlahBaris"`
	TotalNominal int64  `json:"totalNominal"`
	Status       string `json:"status"`
}

type AdminDashboardData struct {
	CurrentAdminRole    string                        `json:"currentAdminRole"`
	CurrentAdminDaerah  string                        `json:"currentAdminDaerah"`
	ActiveScope         string                        `json:"activeScope"`
	LembagaList         []string                      `json:"lembagaList"`
	LembagaDetails      []LembagaDetail               `json:"lembagaDetails"`
	MasterLembaga       []MasterLembagaItem           `json:"masterLembaga"`
	DaerahList          []string                      `json:"daerahList"`
	DaerahConfigs       map[string]DaerahConfigClient `json:"daerahConfigs"`
	TargetDaerahList    []TargetDaerahItem            `json:"targetDaerahList"`
	WaGatewayDaerah     []DaerahWaConfig              `json:"waGatewayDaerah"`
	Members             []AdminMemberItem             `json:"members"`
	TotalGlobal         int64                         `json:"totalGlobal"`
	TotalEstimasiReward int64                         `json:"totalEstimasiReward"`
	GlobalPerJenis      map[string]int64              `json:"globalPerJenis"`
	GlobalPerLK         map[string]int64              `json:"globalPerLK"`
	PembagianHasil      PembagianHasil                `json:"pembagianHasil"`
	PendingApplicants   []PendingApplicant            `json:"pendingApplicants"`
	Admins              []AdminAccount                `json:"admins"`
	ImportBatches       []ImportBatchItem             `json:"importBatches"`
	JenisList           []string                      `json:"jenisList"`
	JenisConfigs        []JenisPenghimpunanItem       `json:"jenisConfigs"`
	Settings            ClientSettings                `json:"settings"`
}

type OrgInfo struct {
	NamaOrganisasi string `json:"namaOrganisasi"`
	NamaKetua      string `json:"namaKetua"`
	TanggalTerbit  string `json:"tanggalTerbit"`
	Tahun          int    `json:"tahun"`
}

type MemberRiwayatItem struct {
	Tanggal string `json:"tanggal"`
	Jenis   string `json:"jenis"`
	Donatur string `json:"donatur"`
	Nominal int64  `json:"nominal"`
	Lk      string `json:"lk,omitempty"`
	Lembaga string `json:"lembaga,omitempty"`
}

type MemberWeeklyItem struct {
	BatchId        string `json:"batchId"`
	Tanggal        string `json:"tanggal"`
	TotalAkumulasi int64  `json:"totalAkumulasi"`
	KenaikanPekan  int64  `json:"kenaikanPekan"`
	Status         string `json:"status"`
}

type MemberPribadi struct {
	IdOrg            string              `json:"idOrg"`
	Nama             string              `json:"nama"`
	NoWa             string              `json:"noWa"`
	Lembaga          string              `json:"lembaga"`
	IdDuta           string              `json:"idDuta"`
	Daerah           string              `json:"daerah"`
	TargetPribadi    int64               `json:"targetPribadi"`
	Terkumpul        int64               `json:"terkumpul"`
	SisaTarget       int64               `json:"sisaTarget"`
	Persentase       any                 `json:"persentase"`
	IsTargetAchieved bool                `json:"isTargetAchieved"`
	CustomCertBase64 string              `json:"customCertBase64"`
	Reward           RewardInfo          `json:"reward"`
	PeringkatGlobal  any                 `json:"peringkatGlobal"`
	TotalDutaGlobal  int                 `json:"totalDutaGlobal"`
	PeringkatLembaga any                 `json:"peringkatLembaga"`
	TotalDutaLembaga int                 `json:"totalDutaLembaga"`
	PerJenis         map[string]int64    `json:"perJenis"`
	PerLK            map[string]int64    `json:"perLK,omitempty"`
	Riwayat          []MemberRiwayatItem `json:"riwayat"`
	RiwayatMingguan  []MemberWeeklyItem  `json:"riwayatMingguan"`
}

type LembagaProgress struct {
	Lembaga   string `json:"lembaga"`
	Target    int64  `json:"target"`
	Terkumpul int64  `json:"terkumpul"`
}

type LeaderboardItem struct {
	IdOrg         string `json:"idOrg"`
	Nama          string `json:"nama"`
	Lembaga       string `json:"lembaga"`
	Terkumpul     int64  `json:"terkumpul"`
	Persentase    any    `json:"persentase"`
	IsCurrentUser bool   `json:"isCurrentUser"`
}

type MemberGlobal struct {
	TotalTarget        int64             `json:"totalTarget"`
	TotalTerkumpul     int64             `json:"totalTerkumpul"`
	Persentase         any               `json:"persentase"`
	PerLembaga         []LembagaProgress `json:"perLembaga"`
	PerJenis           map[string]int64  `json:"perJenis"`
	LeaderboardGlobal  []LeaderboardItem `json:"leaderboardGlobal"`
	LeaderboardLembaga []LeaderboardItem `json:"leaderboardLembaga"`
}

type MemberDashboardResponse struct {
	Success      bool           `json:"success"`
	Message      string         `json:"message,omitempty"`
	Role         string         `json:"role,omitempty"`
	SessionToken string         `json:"sessionToken,omitempty"`
	OrgInfo      *OrgInfo       `json:"orgInfo,omitempty"`
	JenisList    []string       `json:"jenisList,omitempty"`
	Pribadi      *MemberPribadi `json:"pribadi,omitempty"`
	Global       *MemberGlobal  `json:"global,omitempty"`
}

type WaReport struct {
	Sent    int    `json:"sent"`
	Failed  int    `json:"failed"`
	Skipped bool   `json:"skipped"`
	Error   string `json:"error,omitempty"`
}
