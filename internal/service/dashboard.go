package service

import (
	"context"
	"log"
	"sort"
	"strings"
	"time"

	"kitadutazakat/internal/model"
	"kitadutazakat/internal/security"
)

func (s *Service) ResolveEffectiveAdminScope(sess *security.SessionPayload, requestedScope string) string {
	if sess != nil {
		if locked := sess.ScopedDaerah(); locked != "" {
			return locked
		}
	}
	req := strings.TrimSpace(requestedScope)
	if req == "" || strings.EqualFold(req, "ALL") {
		return ""
	}
	return CanonicalDaerahOrWilayah(req)
}

func (s *Service) GetAdminDashboardData(ctx context.Context, sessionToken string, requestedScope ...string) (*model.AdminDashboardData, error) {
	sess, err := s.Sessions.RequireAdmin(ctx, sessionToken)
	if err != nil {
		return nil, err
	}
	reqScope := ""
	if len(requestedScope) > 0 {
		reqScope = requestedScope[0]
	}
	return s.BuildAdminDashboardDataForScope(ctx, sess, s.ResolveEffectiveAdminScope(sess, reqScope))
}

func (s *Service) BuildAdminDashboardData(ctx context.Context) (*model.AdminDashboardData, error) {
	return s.buildAdminDashboardInternal(ctx, true, "", "")
}

func (s *Service) BuildAdminDashboardDataForDaerah(ctx context.Context, scopeDaerah string) (*model.AdminDashboardData, error) {
	canon := CanonicalDaerah(scopeDaerah)
	if canon == "" {
		return s.buildAdminDashboardInternal(ctx, true, "", "")
	}
	return s.buildAdminDashboardInternal(ctx, false, canon, canon)
}

func (s *Service) BuildAdminDashboardDataForScope(ctx context.Context, sess *security.SessionPayload, filterDaerah string) (*model.AdminDashboardData, error) {
	locked := ""
	isSuper := true
	if sess != nil && sess.ScopedDaerah() != "" {
		locked = sess.ScopedDaerah()
		isSuper = false
		filterDaerah = locked
	}
	return s.buildAdminDashboardInternal(ctx, isSuper, locked, filterDaerah)
}

func (s *Service) buildAdminDashboardInternal(ctx context.Context, isSuperAdmin bool, lockedDaerah string, filterDaerah string) (*model.AdminDashboardData, error) {
	scopeDaerah := CanonicalDaerahOrWilayah(filterDaerah)
	isFiltered := scopeDaerah != ""
	isScoped := !isSuperAdmin && lockedDaerah != ""

	jenisConfigs := s.ReadJenisConfigs(ctx)
	visibleJenisList := VisibleJenisNames(jenisConfigs)
	visibleSet := VisibleJenisSet(jenisConfigs)
	targetDaerahItems, targetDaerahMap := s.ReadTargetDaerahConfigs(ctx)
	daerahSettingsMap := s.ReadDaerahSettingsMap(ctx)

	rekapMap := make(map[string]int64)
	rekapMemberJenisMap := make(map[string]map[string]int64)
	rekapMemberLKMap := make(map[string]map[string]int64)
	rekapLembagaMap := make(map[string]int64)
	rekapLembagaDaerahMap := make(map[string]int64)
	rekapDaerahMap := make(map[string]int64)
	batchGroupMap := make(map[string]*model.ImportBatchItem)
	globalPerJenis := NewZeroPerJenisFromList(visibleJenisList)
	lkPerJenis := NewZeroPerJenisFromList(visibleJenisList)
	globalPerLK := NewZeroPerLK()
	var totalGlobal int64

	// Pre-load members (ordered by id ASC) so Cross-LK transactions resolve deterministically to at most ONE owner (BUG-06)
	type rawMemberRow struct {
		id     int64
		target int64
		idOrg  string
		nama   string
		noWa   string
		lbg    string
		idDuta string
		daerah string
	}
	rawMembers := make([]rawMemberRow, 0)
	lkOwnerByIdDuta := make(map[string]string)
	lkOwnerByIdDutaDaerah := make(map[string]string)

	mRows, err := s.Pool.Query(ctx, `
		SELECT id, id_organisasi, nama_lengkap, no_wa, lembaga_zakat, id_duta_lembaga, daerah, target_pribadi
		FROM data_member
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	for mRows.Next() {
		var rm rawMemberRow
		if err := mRows.Scan(&rm.id, &rm.idOrg, &rm.nama, &rm.noWa, &rm.lbg, &rm.idDuta, &rm.daerah, &rm.target); err != nil {
			continue
		}
		rawMembers = append(rawMembers, rm)
		idDutaLower := strings.ToLower(strings.TrimSpace(rm.idDuta))
		memberKey := strings.ToLower(strings.TrimSpace(rm.lbg)) + "|" + idDutaLower
		if idDutaLower != "" {
			if _, exists := lkOwnerByIdDuta[idDutaLower]; !exists {
				lkOwnerByIdDuta[idDutaLower] = memberKey
			}
			if canonD := strings.ToLower(CanonicalDaerah(rm.daerah)); canonD != "" {
				dKey := idDutaLower + "|" + canonD
				if _, exists := lkOwnerByIdDutaDaerah[dKey]; !exists {
					lkOwnerByIdDutaDaerah[dKey] = memberKey
				}
			}
		}
	}
	mRows.Close()

	// 1. Active Rekap_Penghimpunan
	rRows, err := s.Pool.Query(ctx, `
		SELECT tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nominal_terkumpul, batch_id, COALESCE(daerah, ''), COALESCE(lk, '')
		FROM rekap_penghimpunan
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	for rRows.Next() {
		var tglRaw, lbgRaw, idDutaRaw, jenisRaw, batchId, rowDaerah, rowLK string
		var nom int64
		if err := rRows.Scan(&tglRaw, &lbgRaw, &idDutaRaw, &jenisRaw, &nom, &batchId, &rowDaerah, &rowLK); err != nil {
			continue
		}
		if nom <= 0 {
			continue
		}
		if isFiltered && !strings.EqualFold(CanonicalDaerahOrWilayah(rowDaerah), scopeDaerah) {
			continue
		}
		lbg := strings.ToLower(strings.TrimSpace(lbgRaw))
		idDuta := strings.ToLower(strings.TrimSpace(idDutaRaw))
		lkCanon := CanonicalLK(rowLK)
		if lkCanon == "" && IsLKName(lbgRaw) {
			lkCanon = CanonicalLK(lbgRaw)
		}
		jenis := strings.TrimSpace(jenisRaw)
		if jenis == "" {
			jenis = "Infak Sedekah"
		}
		if _, canon, _, ok := ResolveJenisFromConfigs(jenisConfigs, jenis); ok {
			jenis = canon
		}
		batchId = strings.TrimSpace(batchId)

		if batchId != "" {
			bg, ok := batchGroupMap[batchId]
			canonBatchD := CanonicalDaerah(rowDaerah)
			if !ok {
				bg = &model.ImportBatchItem{
					BatchId: batchId,
					Lembaga: strings.TrimSpace(lbgRaw),
					Daerah:  canonBatchD,
					Tanggal: FormatDateDisplay(tglRaw),
					Status:  "Aktif",
				}
				batchGroupMap[batchId] = bg
			} else if canonBatchD != "" && bg.Daerah != "" && !strings.EqualFold(bg.Daerah, canonBatchD) {
				bg.Daerah = "Multi Daerah"
			} else if canonBatchD != "" && bg.Daerah == "" {
				bg.Daerah = canonBatchD
			}
			bg.JumlahBaris++
			bg.TotalNominal += nom
		}

		// Hanya jenis dengan visible = true yang dimasukkan dalam perhitungan target, reward, split & tampilan
		if !visibleSet[strings.ToLower(jenis)] {
			continue
		}

		totalGlobal += nom
		globalPerJenis[jenis] += nom
		if lkCanon != "" {
			globalPerLK[lkCanon] += nom
			lkPerJenis[jenis] += nom
		}

		key := lbg + "|" + idDuta
		if IsLKName(lbgRaw) {
			// Transaksi LK lintas-lembaga (SPM / ADARA / MDR): diatribusikan ke tepat 1 pemilik (prioritas daerah cocok, lalu member terdaftar pertama)
			canonRowDLower := strings.ToLower(CanonicalDaerah(rowDaerah))
			if ownerKey, ok := lkOwnerByIdDutaDaerah[idDuta+"|"+canonRowDLower]; ok && canonRowDLower != "" {
				key = ownerKey
			} else if ownerKey, ok := lkOwnerByIdDuta[idDuta]; ok {
				key = ownerKey
			}
		}
		rekapMap[key] += nom
		if _, ok := rekapMemberJenisMap[key]; !ok {
			rekapMemberJenisMap[key] = NewZeroPerJenisFromList(visibleJenisList)
		}
		rekapMemberJenisMap[key][jenis] += nom
		if lkCanon != "" {
			if _, ok := rekapMemberLKMap[key]; !ok {
				rekapMemberLKMap[key] = NewZeroPerLK()
			}
			rekapMemberLKMap[key][lkCanon] += nom
		}

		// Opsi A: Jika transaksi masuk ke LK (ADARA / SPM / MDR), dana dikreditkan ke LK penerima,
		// bukan ke LAZ asal duta (sehingga total LAZ tidak menggelembung).
		recipientLbg := lbg
		if lkCanon != "" {
			recipientLbg = strings.ToLower(lkCanon)
		}
		rekapLembagaMap[recipientLbg] += nom
		if canonRowD := CanonicalDaerah(rowDaerah); canonRowD != "" {
			rekapDaerahMap[strings.ToLower(canonRowD)] += nom
			rekapLembagaDaerahMap[recipientLbg+"|"+strings.ToLower(canonRowD)] += nom
		}
	}
	rRows.Close()

	// 2. Archived Riwayat_Arsip
	aRows, err := s.Pool.Query(ctx, `
		SELECT tanggal_laporan, lembaga_zakat, nominal_akumulasi, batch_id, COALESCE(daerah, '')
		FROM riwayat_arsip
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	for aRows.Next() {
		var tglLap, lbgRaw, batchId, rowDaerah string
		var nom int64
		if err := aRows.Scan(&tglLap, &lbgRaw, &nom, &batchId, &rowDaerah); err != nil {
			continue
		}
		batchId = strings.TrimSpace(batchId)
		if batchId == "" || nom <= 0 {
			continue
		}
		if isFiltered && !strings.EqualFold(CanonicalDaerahOrWilayah(rowDaerah), scopeDaerah) {
			continue
		}
		bg, ok := batchGroupMap[batchId]
		canonArsipD := CanonicalDaerah(rowDaerah)
		if !ok {
			bg = &model.ImportBatchItem{
				BatchId: batchId,
				Lembaga: strings.TrimSpace(lbgRaw),
				Daerah:  canonArsipD,
				Tanggal: FormatDateDisplay(tglLap),
				Status:  "Diarsipkan",
			}
			batchGroupMap[batchId] = bg
		} else if canonArsipD != "" && bg.Daerah != "" && !strings.EqualFold(bg.Daerah, canonArsipD) {
			bg.Daerah = "Multi Daerah"
		} else if canonArsipD != "" && bg.Daerah == "" {
			bg.Daerah = canonArsipD
		}
		if bg.Status == "Diarsipkan" {
			bg.JumlahBaris++
			bg.TotalNominal += nom
		}
	}
	aRows.Close()

	importBatches := make([]model.ImportBatchItem, 0, len(batchGroupMap))
	for _, b := range batchGroupMap {
		importBatches = append(importBatches, *b)
	}
	sort.Slice(importBatches, func(i, j int) bool {
		return importBatches[i].BatchId > importBatches[j].BatchId
	})

	rewardSplitCfg := s.ReadRewardAndSplitConfig(ctx)
	pembagianHasil := CalculatePembagianPerJenisListWithLK(visibleJenisList, globalPerJenis, lkPerJenis, rewardSplitCfg.PembagianAkad)

	// 3. Members (from pre-loaded rawMembers)
	members := make([]model.AdminMemberItem, 0, len(rawMembers))
	memberCountByLembaga := make(map[string]int)
	memberCountByLembagaDaerah := make(map[string]int)
	memberCountByDaerah := make(map[string]int)
	var totalEstimasiReward int64

	for _, rm := range rawMembers {
		id, target := rm.id, rm.target
		idOrg, nama, noWa, lbg, idDuta, daerah := rm.idOrg, rm.nama, rm.noWa, rm.lbg, rm.idDuta, rm.daerah
		if isFiltered && !strings.EqualFold(CanonicalDaerahOrWilayah(daerah), scopeDaerah) {
			continue
		}
		lbgTrim := strings.TrimSpace(lbg)
		idDutaTrim := strings.TrimSpace(idDuta)
		idDutaLower := strings.ToLower(idDutaTrim)
		key := strings.ToLower(lbgTrim) + "|" + idDutaLower
		terkumpul := rekapMap[key]

		perJenis := NewZeroPerJenisFromList(visibleJenisList)
		if baseJenis := rekapMemberJenisMap[key]; baseJenis != nil {
			for k, v := range baseJenis {
				perJenis[k] += v
			}
		}

		perLK := NewZeroPerLK()
		if baseLK := rekapMemberLKMap[key]; baseLK != nil {
			for k, v := range baseLK {
				perLK[k] += v
			}
		}

		effectiveTarget := ResolveMemberTarget(targetDaerahMap, daerah, target)
		rewardInfo := CalculateRewardForDaerah(perJenis, visibleJenisList, daerahSettingsMap, daerah, rewardSplitCfg)
		totalEstimasiReward += rewardInfo.EstimasiReward
		memberCountByLembaga[strings.ToLower(lbgTrim)]++
		if canonD := CanonicalDaerah(daerah); canonD != "" {
			memberCountByDaerah[strings.ToLower(canonD)]++
			memberCountByLembagaDaerah[strings.ToLower(lbgTrim)+"|"+strings.ToLower(canonD)]++
		}

		members = append(members, model.AdminMemberItem{
			RowIndex:       id,
			IdOrg:          strings.TrimSpace(idOrg),
			Nama:           strings.TrimSpace(nama),
			NoWa:           strings.TrimSpace(noWa),
			Pin:            "••••••",
			Lembaga:        lbgTrim,
			IdDuta:         idDutaTrim,
			Daerah:         strings.TrimSpace(daerah),
			Target:         effectiveTarget,
			Terkumpul:      terkumpul,
			EstimasiReward: rewardInfo.EstimasiReward,
			RewardEligible: rewardInfo.Eligible,
			PerJenis:       perJenis,
			PerLK:          perLK,
		})
	}

	// 4. Lembaga (Global + Per-Daerah)
	lembagaList := make([]string, 0)
	lembagaListSeen := make(map[string]bool)
	lembagaDetails := make([]model.LembagaDetail, 0)

	tRows, err := s.Pool.Query(ctx, `
		SELECT id, lembaga_zakat, COALESCE(daerah, ''), target_kolektif, template_piagam_path
		FROM target_lembaga
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	for tRows.Next() {
		var id, target int64
		var nama, rowDaerah, tmplPath string
		if err := tRows.Scan(&id, &nama, &rowDaerah, &target, &tmplPath); err != nil {
			continue
		}
		nama = strings.TrimSpace(nama)
		if nama == "" {
			continue
		}
		rowDaerah = CanonicalDaerah(rowDaerah)
		if isFiltered && rowDaerah != "" && !strings.EqualFold(rowDaerah, scopeDaerah) {
			continue
		}
		tmplPath = strings.TrimSpace(tmplPath)
		lower := strings.ToLower(nama)

		if !lembagaListSeen[lower] {
			lembagaListSeen[lower] = true
			lembagaList = append(lembagaList, nama)
		}
		terkumpulLbg := rekapLembagaMap[lower]
		memberCountLbg := memberCountByLembaga[lower]
		if rowDaerah != "" {
			dk := lower + "|" + strings.ToLower(rowDaerah)
			terkumpulLbg = rekapLembagaDaerahMap[dk]
			memberCountLbg = memberCountByLembagaDaerah[dk]
		}
		lembagaDetails = append(lembagaDetails, model.LembagaDetail{
			RowIndex:      id,
			Nama:          nama,
			Daerah:        rowDaerah,
			Target:        target,
			HasCustomCert: tmplPath != "" && tmplPath != "-",
			Terkumpul:     terkumpulLbg,
			JumlahMember:  memberCountLbg,
		})
	}
	tRows.Close()

	// 5. Pending Applicants
	pendingApplicants := make([]model.PendingApplicant, 0)
	pRows, err := s.Pool.Query(ctx, `
		SELECT id, timestamp_str, nama_lengkap, no_wa, lembaga_pilihan, domisili_keterangan, link_dokumen, COALESCE(daerah, '')
		FROM pendaftaran_duta
		WHERE status = 'Pending'
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	for pRows.Next() {
		var a model.PendingApplicant
		var appDaerah string
		if err := pRows.Scan(&a.RowIndex, &a.Timestamp, &a.Nama, &a.NoWa, &a.Lembaga, &a.Keterangan, &a.FileUrl, &appDaerah); err == nil {
			if isScoped {
				resolvedAppDaerah := CanonicalDaerah(appDaerah)
				if resolvedAppDaerah == "" {
					resolvedAppDaerah = CanonicalDaerah(a.Keterangan)
				}
				if !strings.EqualFold(resolvedAppDaerah, scopeDaerah) {
					continue
				}
			}
			pendingApplicants = append(pendingApplicants, a)
		}
	}
	pRows.Close()

	// 6. Admins (Super Admin melihat semua admin; Admin Daerah melihat admin daerah wilayahnya sendiri)
	admins := make([]model.AdminAccount, 0)
	var adRowsQuery string
	var adRowsArgs []any
	if !isScoped {
		adRowsQuery = `SELECT id, no_wa, nama_admin, COALESCE(admin_role, 'super_admin'), COALESCE(daerah, '') FROM data_admin ORDER BY id ASC`
	} else {
		adRowsQuery = `SELECT id, no_wa, nama_admin, COALESCE(admin_role, 'super_admin'), COALESCE(daerah, '') FROM data_admin WHERE LOWER(COALESCE(admin_role, '')) = 'admin_daerah' AND LOWER(COALESCE(daerah, '')) = LOWER($1) ORDER BY id ASC`
		adRowsArgs = []any{lockedDaerah}
	}
	adRows, err := s.Pool.Query(ctx, adRowsQuery, adRowsArgs...)
	if err != nil {
		return nil, err
	}
	for adRows.Next() {
		var id int64
		var noWa, nama, aRole, aDaerah string
		if err := adRows.Scan(&id, &noWa, &nama, &aRole, &aDaerah); err == nil {
			if strings.TrimSpace(nama) == "" {
				nama = "Admin"
			}
			aRole = strings.ToLower(strings.TrimSpace(aRole))
			aDaerah = CanonicalDaerah(aDaerah)
			if aRole != "admin_daerah" || aDaerah == "" {
				aRole = "super_admin"
				aDaerah = ""
			}
			admins = append(admins, model.AdminAccount{
				RowIndex:  id,
				NoWa:      strings.TrimSpace(noWa),
				Pin:       "••••••",
				Nama:      strings.TrimSpace(nama),
				AdminRole: aRole,
				Daerah:    aDaerah,
			})
		}
	}
	adRows.Close()

	// 7. Target Kolektif & Capaian Per Daerah (+ Wilayah Banten Duta Khusus untuk Super Admin)
	var khususDutaCount int
	var khususTerkumpul int64
	if !isScoped {
		_ = s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM whitelist_duta_khusus WHERE aktif = TRUE`).Scan(&khususDutaCount)
		tkRows, err := s.Pool.Query(ctx, `
			SELECT COALESCE(NULLIF(TRIM(jenis_kanonik), ''), NULLIF(TRIM(program_id), ''), COALESCE(jenis_raw, '')), nominal
			FROM transaksi_khusus
			WHERE UPPER(status) = 'VERIFIED' AND nominal > 0
		`)
		if err == nil {
			for tkRows.Next() {
				var jRaw string
				var nom int64
				if err := tkRows.Scan(&jRaw, &nom); err != nil {
					continue
				}
				jenis := strings.TrimSpace(jRaw)
				if jenis == "" {
					jenis = "Infak Sedekah"
				}
				if _, canon, _, ok := ResolveJenisFromConfigs(jenisConfigs, jenis); ok {
					jenis = canon
				}
				if !visibleSet[strings.ToLower(jenis)] {
					continue
				}
				khususTerkumpul += nom
			}
			tkRows.Close()
		}
	}

	targetDaerahList := make([]model.TargetDaerahItem, 0, len(targetDaerahItems))
	for _, td := range targetDaerahItems {
		if isFiltered {
			if !strings.EqualFold(td.Daerah, scopeDaerah) {
				continue
			}
		}
		item := td
		if item.Kategori == "khusus" {
			item.JumlahDuta = khususDutaCount
			item.Terkumpul = khususTerkumpul
		} else {
			keyD := strings.ToLower(item.Daerah)
			item.JumlahDuta = memberCountByDaerah[keyD]
			item.Terkumpul = rekapDaerahMap[keyD]
		}
		item.TargetKolektif = int64(item.JumlahDuta) * item.TargetPerDuta
		item.Persentase = FormatPersenStr(item.Terkumpul, item.TargetKolektif)
		targetDaerahList = append(targetDaerahList, item)
	}

	baseSettings := s.ReadWaConfig(ctx)
	outDaerahList := DaftarDaerah
	outWaDaerah := s.ReadWaGatewayDaerahClient(ctx)
	currentAdminRole := "super_admin"
	currentAdminDaerah := ""
	activeScope := "ALL"
	if isFiltered {
		activeScope = scopeDaerah
	}
	if isScoped {
		currentAdminRole = "admin_daerah"
		currentAdminDaerah = lockedDaerah
		activeScope = lockedDaerah
		outDaerahList = []string{lockedDaerah}
		filteredWa := make([]model.DaerahWaConfig, 0, 1)
		for _, dg := range outWaDaerah {
			if strings.EqualFold(dg.Daerah, lockedDaerah) {
				filteredWa = append(filteredWa, dg)
			}
		}
		outWaDaerah = filteredWa
	}
	daerahConfigsClient := s.ReadDaerahConfigsClient(ctx, lockedDaerah)

	return &model.AdminDashboardData{
		CurrentAdminRole:    currentAdminRole,
		CurrentAdminDaerah:  currentAdminDaerah,
		ActiveScope:         activeScope,
		LembagaList:         lembagaList,
		LembagaDetails:      lembagaDetails,
		MasterLembaga:       baseSettings.MasterLembaga,
		DaerahList:          outDaerahList,
		DaerahConfigs:       daerahConfigsClient,
		TargetDaerahList:    targetDaerahList,
		WaGatewayDaerah:     outWaDaerah,
		Members:             members,
		TotalGlobal:         totalGlobal,
		TotalEstimasiReward: totalEstimasiReward,
		GlobalPerJenis:      globalPerJenis,
		GlobalPerLK:         globalPerLK,
		PembagianHasil:      pembagianHasil,
		PendingApplicants:   pendingApplicants,
		Admins:              admins,
		ImportBatches:       importBatches,
		JenisList:           visibleJenisList,
		JenisConfigs:        jenisConfigs,
		Settings: model.ClientSettings{
			Provider:          baseSettings.Provider,
			ApiKey:            "", // K-03: never send API key to client
			HasApiKey:         strings.TrimSpace(baseSettings.ApiKey) != "",
			RestApiKey:        "", // Separate key, never send to client
			HasRestApiKey:     strings.TrimSpace(baseSettings.RestApiKey) != "",
			OutboundApiUrl:    baseSettings.OutboundApiUrl,
			HasOutboundApiKey: strings.TrimSpace(baseSettings.OutboundApiKey) != "",
			CustomEndpoint:    baseSettings.CustomEndpoint,
			UrlPortal:         baseSettings.UrlPortal,
			NamaOrganisasi:    baseSettings.NamaOrganisasi,
			NamaKetua:         baseSettings.NamaKetua,
			IdOrganisasiTetap: baseSettings.IdOrganisasiTetap,
			TplCapaian:        baseSettings.TplCapaian,
			TplAktivasi:       baseSettings.TplAktivasi,
			TplAkun:           baseSettings.TplAkun,
			RewardMinNominal:  rewardSplitCfg.RewardMinNominal,
			RewardPersen:      rewardSplitCfg.RewardPersen,
			PembagianAkad:     rewardSplitCfg.PembagianAkad,
			MasterLembaga:     baseSettings.MasterLembaga,
		},
	}, nil
}

func (s *Service) BuildMemberDashboardData(ctx context.Context, cleanWa string) (*model.MemberDashboardResponse, error) {
	type mInfo struct {
		idOrg         string
		nama          string
		noWa          string
		noWaNorm      string
		lembaga       string
		idDuta        string
		daerah        string
		targetPribadi int64
	}

	mRows, err := s.Pool.Query(ctx, `
		SELECT id_organisasi, nama_lengkap, no_wa, no_wa_norm, lembaga_zakat, id_duta_lembaga, daerah, target_pribadi
		FROM data_member
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}

	_, targetDaerahMap := s.ReadTargetDaerahConfigs(ctx)
	allMembers := make([]mInfo, 0)
	var current *mInfo
	for mRows.Next() {
		var m mInfo
		if err := mRows.Scan(&m.idOrg, &m.nama, &m.noWa, &m.noWaNorm, &m.lembaga, &m.idDuta, &m.daerah, &m.targetPribadi); err != nil {
			continue
		}
		m.idOrg = strings.TrimSpace(m.idOrg)
		m.nama = strings.TrimSpace(m.nama)
		m.noWa = strings.TrimSpace(m.noWa)
		m.lembaga = strings.TrimSpace(m.lembaga)
		m.idDuta = strings.TrimSpace(m.idDuta)
		m.daerah = strings.TrimSpace(m.daerah)
		m.targetPribadi = ResolveMemberTarget(targetDaerahMap, m.daerah, m.targetPribadi)
		allMembers = append(allMembers, m)
		if security.NormalizeWa(m.noWaNorm) == cleanWa || security.NormalizeWa(m.noWa) == cleanWa {
			cp := m
			current = &cp
		}
	}
	mRows.Close()

	if current == nil {
		return &model.MemberDashboardResponse{Success: false, Message: "Data member tidak ditemukan."}, nil
	}

	// Target lembaga
	rekapPerLembaga := make(map[string]*model.LembagaProgress)
	lembagaOrder := make([]string, 0)
	var totalTargetGlobal int64
	var memberCertPath string

	tRows, err := s.Pool.Query(ctx, `SELECT lembaga_zakat, COALESCE(daerah, ''), target_kolektif, template_piagam_path FROM target_lembaga ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	memberCertRegional := false
	currentCanonDaerah := CanonicalDaerah(current.daerah)
	for tRows.Next() {
		var nama, rowDaerah, tmplPath string
		var target int64
		if err := tRows.Scan(&nama, &rowDaerah, &target, &tmplPath); err != nil {
			continue
		}
		nama = strings.TrimSpace(nama)
		if nama == "" {
			continue
		}
		rowDaerah = CanonicalDaerah(rowDaerah)
		if _, exists := rekapPerLembaga[nama]; !exists {
			rekapPerLembaga[nama] = &model.LembagaProgress{Lembaga: nama, Target: target, Terkumpul: 0}
			lembagaOrder = append(lembagaOrder, nama)
			totalTargetGlobal += target
		}
		if strings.EqualFold(nama, current.lembaga) && strings.TrimSpace(tmplPath) != "" && strings.TrimSpace(tmplPath) != "-" {
			if rowDaerah != "" && currentCanonDaerah != "" && strings.EqualFold(rowDaerah, currentCanonDaerah) {
				memberCertPath = strings.TrimSpace(tmplPath)
				memberCertRegional = true
			} else if rowDaerah == "" && !memberCertRegional && memberCertPath == "" {
				memberCertPath = strings.TrimSpace(tmplPath)
			}
		}
	}
	tRows.Close()

	jenisConfigs := s.ReadJenisConfigs(ctx)
	visibleJenisList := VisibleJenisNames(jenisConfigs)
	visibleSet := VisibleJenisSet(jenisConfigs)

	kategoriPribadi := NewZeroPerJenisFromList(visibleJenisList)
	kategoriGlobal := NewZeroPerJenisFromList(visibleJenisList)
	perLKPribadi := NewZeroPerLK()
	var totalTerkumpulPribadi, totalTerkumpulGlobal int64
	rincianAktif := make([]model.MemberRiwayatItem, 0)
	capaiMap := make(map[string]int64)
	memberKeyByIdDuta := make(map[string]string, len(allMembers))
	memberKeyByIdDutaDaerah := make(map[string]string, len(allMembers))
	for _, m := range allMembers {
		idLower := strings.ToLower(m.idDuta)
		mKey := strings.ToLower(m.lembaga) + "|" + idLower
		if _, exists := memberKeyByIdDuta[idLower]; !exists {
			memberKeyByIdDuta[idLower] = mKey
		}
		if canonD := strings.ToLower(CanonicalDaerah(m.daerah)); canonD != "" {
			dk := idLower + "|" + canonD
			if _, exists := memberKeyByIdDutaDaerah[dk]; !exists {
				memberKeyByIdDutaDaerah[dk] = mKey
			}
		}
	}
	currentMemberKey := strings.ToLower(current.lembaga) + "|" + strings.ToLower(current.idDuta)
	var activeBatchId, activeTanggal string

	rRows, err := s.Pool.Query(ctx, `
		SELECT tanggal_update, lembaga_zakat, id_duta_lembaga, jenis_penghimpunan, nama_donatur, nominal_terkumpul, batch_id, COALESCE(daerah, ''), COALESCE(lk, '')
		FROM rekap_penghimpunan
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	for rRows.Next() {
		var tglRaw, lbg, idDuta, jenis, donatur, batchId, rowDaerah, rowLK string
		var nom int64
		if err := rRows.Scan(&tglRaw, &lbg, &idDuta, &jenis, &donatur, &nom, &batchId, &rowDaerah, &rowLK); err != nil {
			continue
		}
		if nom <= 0 {
			continue
		}
		tgl := FormatDateDisplay(tglRaw)
		lbg = strings.TrimSpace(lbg)
		idDuta = strings.TrimSpace(idDuta)
		lkCanon := CanonicalLK(rowLK)
		if lkCanon == "" && IsLKName(lbg) {
			lkCanon = CanonicalLK(lbg)
		}
		jenis = strings.TrimSpace(jenis)
		if jenis == "" {
			jenis = "Infak Sedekah"
		}
		if _, canon, _, ok := ResolveJenisFromConfigs(jenisConfigs, jenis); ok {
			jenis = canon
		}
		if !visibleSet[strings.ToLower(jenis)] {
			continue
		}
		donatur = strings.TrimSpace(donatur)
		if donatur == "" {
			donatur = "Donatur"
		}
		batchId = strings.TrimSpace(batchId)
		if batchId == "" {
			batchId = "AKTIF"
		}

		totalTerkumpulGlobal += nom
		kategoriGlobal[jenis] += nom

		recipientLbgName := lbg
		if lkCanon != "" {
			recipientLbgName = lkCanon
		}
		if _, ok := rekapPerLembaga[recipientLbgName]; !ok {
			rekapPerLembaga[recipientLbgName] = &model.LembagaProgress{Lembaga: recipientLbgName, Target: 0, Terkumpul: 0}
			lembagaOrder = append(lembagaOrder, recipientLbgName)
		}
		rekapPerLembaga[recipientLbgName].Terkumpul += nom

		mapKey := strings.ToLower(lbg) + "|" + strings.ToLower(idDuta)
		if IsLKName(lbg) {
			idLower := strings.ToLower(idDuta)
			canonRowDLower := strings.ToLower(CanonicalDaerah(rowDaerah))
			if ownerKey, ok := memberKeyByIdDutaDaerah[idLower+"|"+canonRowDLower]; ok && canonRowDLower != "" {
				mapKey = ownerKey
			} else if ownerKey, ok := memberKeyByIdDuta[idLower]; ok {
				mapKey = ownerKey
			}
		}
		capaiMap[mapKey] += nom

		isCurrentOwner := mapKey == currentMemberKey
		if isCurrentOwner {
			totalTerkumpulPribadi += nom
			kategoriPribadi[jenis] += nom
			if lkCanon != "" {
				perLKPribadi[lkCanon] += nom
			}
			activeBatchId = batchId
			activeTanggal = tgl
			rincianAktif = append(rincianAktif, model.MemberRiwayatItem{
				Tanggal: tgl,
				Jenis:   jenis,
				Donatur: donatur,
				Nominal: nom,
				Lk:      lkCanon,
				Lembaga: lbg,
			})
		}
	}
	rRows.Close()

	// Reverse rincianAktif (latest first)
	for i, j := 0, len(rincianAktif)-1; i < j; i, j = i+1, j-1 {
		rincianAktif[i], rincianAktif[j] = rincianAktif[j], rincianAktif[i]
	}

	isTargetAchieved := current.targetPribadi > 0 && totalTerkumpulPribadi >= current.targetPribadi
	customCertBase64 := ""
	if isTargetAchieved && memberCertPath != "" {
		if dataURI, err := s.Storage.ReadAsDataURI(memberCertPath); err == nil {
			customCertBase64 = dataURI
		} else {
			log.Printf("[MemberDashboard] Gagal baca template piagam %s: %v", memberCertPath, err)
		}
	}

	// Weekly trend snapshots from riwayat_arsip
	snapshotMap := make(map[string]*model.MemberWeeklyItem)
	aRows, err := s.Pool.Query(ctx, `
		SELECT tanggal_laporan, jenis_penghimpunan, nominal_akumulasi, batch_id
		FROM riwayat_arsip
		WHERE LOWER(lembaga_zakat) = LOWER($1) AND LOWER(id_duta_lembaga) = LOWER($2) AND nominal_akumulasi > 0
		ORDER BY id ASC
	`, current.lembaga, current.idDuta)
	if err == nil {
		for aRows.Next() {
			var tglLap, jenisArsip, bId string
			var nom int64
			if err := aRows.Scan(&tglLap, &jenisArsip, &nom, &bId); err != nil {
				continue
			}
			jenisArsip = strings.TrimSpace(jenisArsip)
			if jenisArsip == "" {
				jenisArsip = "Infak Sedekah"
			}
			if _, canon, _, ok := ResolveJenisFromConfigs(jenisConfigs, jenisArsip); ok {
				jenisArsip = canon
			}
			if !visibleSet[strings.ToLower(jenisArsip)] {
				continue
			}
			tglDisp := FormatDateDisplay(tglLap)
			bId = strings.TrimSpace(bId)
			if bId == "" {
				bId = "ARSIP-" + tglDisp
			}
			snap, ok := snapshotMap[bId]
			if !ok {
				snap = &model.MemberWeeklyItem{
					BatchId: bId,
					Tanggal: tglDisp,
					Status:  "Arsip Pekan Sebelumnya",
				}
				snapshotMap[bId] = snap
			}
			snap.TotalAkumulasi += nom
		}
		aRows.Close()
	}

	if totalTerkumpulPribadi > 0 {
		curKey := activeBatchId
		if curKey == "" {
			curKey = "PERIODE-AKTIF"
		}
		tgl := activeTanggal
		if tgl == "" {
			tgl = "Terkini"
		}
		snapshotMap[curKey] = &model.MemberWeeklyItem{
			BatchId:        curKey,
			Tanggal:        tgl,
			TotalAkumulasi: totalTerkumpulPribadi,
			Status:         "Capaian Aktif Terkini",
		}
	}

	kronologis := make([]model.MemberWeeklyItem, 0, len(snapshotMap))
	for _, v := range snapshotMap {
		kronologis = append(kronologis, *v)
	}
	sort.Slice(kronologis, func(i, j int) bool {
		return kronologis[i].BatchId < kronologis[j].BatchId
	})
	for i := range kronologis {
		var prev int64
		if i > 0 {
			prev = kronologis[i-1].TotalAkumulasi
		}
		kronologis[i].KenaikanPekan = kronologis[i].TotalAkumulasi - prev
	}
	// Reverse kronologis (latest first)
	for i, j := 0, len(kronologis)-1; i < j; i, j = i+1, j-1 {
		kronologis[i], kronologis[j] = kronologis[j], kronologis[i]
	}

	// Dual leaderboard
	rankedGlobal := make([]model.LeaderboardItem, 0, len(allMembers))
	for _, m := range allMembers {
		key := strings.ToLower(m.lembaga) + "|" + strings.ToLower(m.idDuta)
		terkumpul := capaiMap[key]
		rankedGlobal = append(rankedGlobal, model.LeaderboardItem{
			IdOrg:         m.idOrg,
			Nama:          m.nama,
			Lembaga:       m.lembaga,
			Terkumpul:     terkumpul,
			Persentase:    FormatPersenStr(terkumpul, m.targetPribadi),
			IsCurrentUser: m.idOrg == current.idOrg && m.idDuta == current.idDuta && strings.EqualFold(m.lembaga, current.lembaga),
		})
	}
	sort.SliceStable(rankedGlobal, func(i, j int) bool {
		return rankedGlobal[i].Terkumpul > rankedGlobal[j].Terkumpul
	})

	var myGlobalRank any = "-"
	for idx, item := range rankedGlobal {
		if item.IsCurrentUser {
			myGlobalRank = idx + 1
			break
		}
	}

	rankedLembaga := make([]model.LeaderboardItem, 0)
	for _, item := range rankedGlobal {
		if strings.EqualFold(item.Lembaga, current.lembaga) {
			rankedLembaga = append(rankedLembaga, item)
		}
	}
	var myLembagaRank any = "-"
	for idx, item := range rankedLembaga {
		if item.IsCurrentUser {
			myLembagaRank = idx + 1
			break
		}
	}

	topGlobal := rankedGlobal
	if len(topGlobal) > 10 {
		topGlobal = topGlobal[:10]
	}
	topLembaga := rankedLembaga
	if len(topLembaga) > 10 {
		topLembaga = topLembaga[:10]
	}

	perLembagaSlice := make([]model.LembagaProgress, 0, len(lembagaOrder))
	for _, name := range lembagaOrder {
		if lp, ok := rekapPerLembaga[name]; ok {
			perLembagaSlice = append(perLembagaSlice, *lp)
		}
	}

	sysCfg := s.ReadWaConfig(ctx)
	rewardSplitCfg := s.ReadRewardAndSplitConfig(ctx)
	daerahSettingsMap := s.ReadDaerahSettingsMap(ctx)
	orgIdentity := ResolveOrgIdentityForDaerah(sysCfg, daerahSettingsMap, current.daerah)
	rewardInfo := CalculateRewardForDaerah(kategoriPribadi, visibleJenisList, daerahSettingsMap, current.daerah, rewardSplitCfg)
	now := time.Now().In(s.Timezone)

	sisaTarget := current.targetPribadi - totalTerkumpulPribadi
	if sisaTarget < 0 {
		sisaTarget = 0
	}

	return &model.MemberDashboardResponse{
		Success: true,
		Role:    "member",
		OrgInfo: &model.OrgInfo{
			NamaOrganisasi: orgIdentity.NamaOrganisasi,
			NamaKetua:      orgIdentity.NamaKetua,
			TanggalTerbit:  FormatTanggalID(now),
			Tahun:          now.Year(),
		},
		JenisList: visibleJenisList,
		Pribadi: &model.MemberPribadi{
			IdOrg:            current.idOrg,
			Nama:             current.nama,
			NoWa:             current.noWa,
			Lembaga:          current.lembaga,
			IdDuta:           current.idDuta,
			Daerah:           current.daerah,
			TargetPribadi:    current.targetPribadi,
			Terkumpul:        totalTerkumpulPribadi,
			SisaTarget:       sisaTarget,
			Persentase:       FormatPersenStr(totalTerkumpulPribadi, current.targetPribadi),
			IsTargetAchieved: isTargetAchieved,
			CustomCertBase64: customCertBase64,
			Reward:           rewardInfo,
			PeringkatGlobal:  myGlobalRank,
			TotalDutaGlobal:  len(rankedGlobal),
			PeringkatLembaga: myLembagaRank,
			TotalDutaLembaga: len(rankedLembaga),
			PerJenis:         kategoriPribadi,
			PerLK:            perLKPribadi,
			Riwayat:          rincianAktif,
			RiwayatMingguan:  kronologis,
		},
		Global: &model.MemberGlobal{
			TotalTarget:        totalTargetGlobal,
			TotalTerkumpul:     totalTerkumpulGlobal,
			Persentase:         FormatPersenStr(totalTerkumpulGlobal, totalTargetGlobal),
			PerLembaga:         perLembagaSlice,
			PerJenis:           kategoriGlobal,
			LeaderboardGlobal:  topGlobal,
			LeaderboardLembaga: topLembaga,
		},
	}, nil
}
