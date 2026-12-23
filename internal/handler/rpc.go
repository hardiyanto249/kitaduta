package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"kitadutazakat/internal/service"
)

type rpcRequest struct {
	Args []json.RawMessage `json:"args"`
}

func decodeArg[T any](args []json.RawMessage, idx int) (T, error) {
	var zero T
	if idx >= len(args) || len(args[idx]) == 0 || string(args[idx]) == "null" {
		return zero, nil
	}
	var out T
	if err := json.Unmarshal(args[idx], &out); err != nil {
		return zero, err
	}
	return out, nil
}

func decodeInt64Arg(args []json.RawMessage, idx int) int64 {
	if idx >= len(args) || len(args[idx]) == 0 || string(args[idx]) == "null" {
		return 0
	}
	var f float64
	if err := json.Unmarshal(args[idx], &f); err == nil {
		return int64(f)
	}
	var s string
	if err := json.Unmarshal(args[idx], &s); err == nil {
		var n int64
		_, _ = fmt.Sscanf(strings.TrimSpace(s), "%d", &n)
		return n
	}
	return 0
}

func (h *Handler) handleRPC(w http.ResponseWriter, r *http.Request) {
	method := r.PathValue("method")

	// Limit body size to 10 MB (to accommodate base64 file/certificate uploads & batch imports)
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)

	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Payload RPC tidak valid: " + err.Error()})
		return
	}

	ctx := r.Context()
	args := req.Args

	var (
		res any
		err error
	)

	switch method {
	case "getPublicInitData":
		res, err = h.Svc.GetPublicInitData(ctx)

	case "submitPendaftaranDuta":
		var form service.RegisterForm
		if form, err = decodeArg[service.RegisterForm](args, 0); err == nil {
			res, err = h.Svc.SubmitPendaftaranDuta(ctx, form)
		}

	case "requestForgotPin":
		noWa, _ := decodeArg[string](args, 0)
		res, err = h.Svc.RequestForgotPin(ctx, noWa)

	case "loginUser":
		noWa, _ := decodeArg[string](args, 0)
		pin, _ := decodeArg[string](args, 1)
		res, err = h.Svc.LoginUser(ctx, noWa, pin)

	case "destroySessionToken":
		token, _ := decodeArg[string](args, 0)
		res, err = h.Svc.DestroySessionToken(ctx, token)

	case "getMemberSessionData":
		token, _ := decodeArg[string](args, 0)
		res, err = h.Svc.GetMemberSessionData(ctx, token)

	case "changeMemberPin":
		token, _ := decodeArg[string](args, 0)
		oldPin, _ := decodeArg[string](args, 1)
		newPin, _ := decodeArg[string](args, 2)
		res, err = h.Svc.ChangeMemberPin(ctx, token, oldPin, newPin)

	case "getAdminDashboardData":
		token, _ := decodeArg[string](args, 0)
		reqScope, _ := decodeArg[string](args, 1)
		res, err = h.Svc.GetAdminDashboardData(ctx, token, reqScope)

	case "addSinglePenghimpunan":
		token, _ := decodeArg[string](args, 0)
		var form service.SinglePenghimpunanForm
		if form, err = decodeArg[service.SinglePenghimpunanForm](args, 1); err == nil {
			res, err = h.Svc.AddSinglePenghimpunan(ctx, token, form)
		}

	case "importRekapBatch":
		token, _ := decodeArg[string](args, 0)
		lembaga, _ := decodeArg[string](args, 1)
		var rows []service.ImportRekapRow
		if rows, err = decodeArg[[]service.ImportRekapRow](args, 2); err == nil {
			sendWa, _ := decodeArg[bool](args, 3)
			daerah, _ := decodeArg[string](args, 4)
			importMode, _ := decodeArg[string](args, 5)
			res, err = h.Svc.ImportRekapBatch(ctx, token, lembaga, rows, sendWa, daerah, importMode)
		}

	case "rollbackImportBatch":
		token, _ := decodeArg[string](args, 0)
		batchId, _ := decodeArg[string](args, 1)
		res, err = h.Svc.RollbackImportBatch(ctx, token, batchId)

	case "addMember":
		token, _ := decodeArg[string](args, 0)
		var form service.MemberForm
		if form, err = decodeArg[service.MemberForm](args, 1); err == nil {
			res, err = h.Svc.AddMember(ctx, token, form)
		}

	case "importMembersBatch":
		token, _ := decodeArg[string](args, 0)
		defaultLembaga, _ := decodeArg[string](args, 1)
		var rows []service.MemberForm
		if rows, err = decodeArg[[]service.MemberForm](args, 2); err == nil {
			defaultDaerah, _ := decodeArg[string](args, 3)
			autoCalcTarget := true
			if len(args) > 4 && len(args[4]) > 0 && string(args[4]) != "null" {
				if parsedBool, bErr := decodeArg[bool](args, 4); bErr == nil {
					autoCalcTarget = parsedBool
				}
			}
			res, err = h.Svc.ImportMembersBatch(ctx, token, defaultLembaga, rows, defaultDaerah, autoCalcTarget)
		}

	case "updateMember":
		token, _ := decodeArg[string](args, 0)
		var form service.MemberForm
		if form, err = decodeArg[service.MemberForm](args, 1); err == nil {
			res, err = h.Svc.UpdateMember(ctx, token, form)
		}

	case "deleteMember":
		token, _ := decodeArg[string](args, 0)
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.DeleteMember(ctx, token, rowIndex)

	case "resetMemberPinByAdmin":
		token, _ := decodeArg[string](args, 0)
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.ResetMemberPinByAdmin(ctx, token, rowIndex)

	case "sendSingleMemberCapaianWa":
		token, _ := decodeArg[string](args, 0)
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.SendSingleMemberCapaianWa(ctx, token, rowIndex)

	case "sendMemberAccountInfo":
		token, _ := decodeArg[string](args, 0)
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.SendMemberAccountInfo(ctx, token, rowIndex)

	case "sendManualBlastToAll":
		token, _ := decodeArg[string](args, 0)
		res, err = h.Svc.SendManualBlastToAll(ctx, token)

	case "approveApplicant":
		token, _ := decodeArg[string](args, 0)
		var payload service.ApproveApplicantPayload
		if payload, err = decodeArg[service.ApproveApplicantPayload](args, 1); err == nil {
			res, err = h.Svc.ApproveApplicant(ctx, token, payload)
		}

	case "rejectApplicant":
		token, _ := decodeArg[string](args, 0)
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.RejectApplicant(ctx, token, rowIndex)

	case "addLembaga":
		token, _ := decodeArg[string](args, 0)
		var form service.LembagaForm
		if form, err = decodeArg[service.LembagaForm](args, 1); err == nil {
			res, err = h.Svc.AddLembaga(ctx, token, form)
		}

	case "updateLembaga":
		token, _ := decodeArg[string](args, 0)
		var form service.LembagaForm
		if form, err = decodeArg[service.LembagaForm](args, 1); err == nil {
			res, err = h.Svc.UpdateLembaga(ctx, token, form)
		}

	case "deleteLembaga":
		token, _ := decodeArg[string](args, 0)
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.DeleteLembaga(ctx, token, rowIndex)

	case "saveSystemSettings":
		token, _ := decodeArg[string](args, 0)
		var form service.SaveSettingsForm
		if form, err = decodeArg[service.SaveSettingsForm](args, 1); err == nil {
			res, err = h.Svc.SaveSystemSettings(ctx, token, form)
		}

	case "saveDaerahSettings":
		token, _ := decodeArg[string](args, 0)
		var form service.SaveDaerahSettingsForm
		if form, err = decodeArg[service.SaveDaerahSettingsForm](args, 1); err == nil {
			res, err = h.Svc.SaveDaerahSettings(ctx, token, form)
		}

	case "testOutboundApi":
		token, _ := decodeArg[string](args, 0)
		daerah, _ := decodeArg[string](args, 1)
		res, err = h.Svc.TestOutboundApi(ctx, token, daerah)

	case "syncHakDaerahNow":
		token, _ := decodeArg[string](args, 0)
		daerah, _ := decodeArg[string](args, 1)
		res, err = h.Svc.SyncHakDaerahNow(ctx, token, daerah)

	case "addJenisPenghimpunan":
		token, _ := decodeArg[string](args, 0)
		var form service.JenisForm
		if form, err = decodeArg[service.JenisForm](args, 1); err == nil {
			res, err = h.Svc.AddJenisPenghimpunan(ctx, token, form)
		}

	case "updateJenisPenghimpunan":
		token, _ := decodeArg[string](args, 0)
		var form service.JenisForm
		if form, err = decodeArg[service.JenisForm](args, 1); err == nil {
			res, err = h.Svc.UpdateJenisPenghimpunan(ctx, token, form)
		}

	case "toggleJenisVisible":
		token, _ := decodeArg[string](args, 0)
		id := decodeInt64Arg(args, 1)
		visible, _ := decodeArg[bool](args, 2)
		res, err = h.Svc.ToggleJenisVisible(ctx, token, id, visible)

	case "deleteJenisPenghimpunan":
		token, _ := decodeArg[string](args, 0)
		id := decodeInt64Arg(args, 1)
		res, err = h.Svc.DeleteJenisPenghimpunan(ctx, token, id)

	case "saveTargetDaerahConfig":
		token, _ := decodeArg[string](args, 0)
		var items []service.TargetDaerahFormItem
		if items, err = decodeArg[[]service.TargetDaerahFormItem](args, 1); err == nil {
			res, err = h.Svc.SaveTargetDaerahConfig(ctx, token, items)
		}

	case "testSendWa":
		token, _ := decodeArg[string](args, 0)
		targetPhone, _ := decodeArg[string](args, 1)
		res, err = h.Svc.TestSendWa(ctx, token, targetPhone)

	case "saveWaGatewayDaerah":
		token, _ := decodeArg[string](args, 0)
		var form service.SaveWaGatewayDaerahForm
		if form, err = decodeArg[service.SaveWaGatewayDaerahForm](args, 1); err == nil {
			res, err = h.Svc.SaveWaGatewayDaerah(ctx, token, form)
		}

	case "testSendWaDaerah":
		token, _ := decodeArg[string](args, 0)
		daerah, _ := decodeArg[string](args, 1)
		targetPhone, _ := decodeArg[string](args, 2)
		res, err = h.Svc.TestSendWaDaerah(ctx, token, daerah, targetPhone)

	case "addAdmin":
		token, _ := decodeArg[string](args, 0)
		var form service.AdminForm
		if form, err = decodeArg[service.AdminForm](args, 1); err == nil {
			res, err = h.Svc.AddAdmin(ctx, token, form)
		}

	case "updateAdmin":
		token, _ := decodeArg[string](args, 0)
		var form service.AdminForm
		if form, err = decodeArg[service.AdminForm](args, 1); err == nil {
			res, err = h.Svc.UpdateAdmin(ctx, token, form)
		}

	case "deleteAdmin":
		token, _ := decodeArg[string](args, 0)
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.DeleteAdmin(ctx, token, rowIndex)

	case "getHarfaSyncConfig":
		token, _ := decodeArg[string](args, 0)
		res, err = h.Svc.GetHarfaSyncConfig(ctx, token)

	case "saveHarfaSyncConfig":
		token, _ := decodeArg[string](args, 0)
		var form service.HarfaSyncConfigForm
		if form, err = decodeArg[service.HarfaSyncConfigForm](args, 1); err == nil {
			res, err = h.Svc.SaveHarfaSyncConfig(ctx, token, form)
		}

	case "testHarfaPing":
		token, _ := decodeArg[string](args, 0)
		res, err = h.Svc.TestHarfaPing(ctx, token)

	case "runHarfaSyncNow":
		token, _ := decodeArg[string](args, 0)
		dari, _ := decodeArg[string](args, 1)
		sampai, _ := decodeArg[string](args, 2)
		res, err = h.Svc.RunHarfaSyncNow(ctx, token, dari, sampai)

	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Fungsi RPC tidak dikenal: " + method})
		return
	}

	if err != nil {
		status := http.StatusInternalServerError
		if strings.HasPrefix(err.Error(), "Akses ditolak:") {
			status = http.StatusUnauthorized
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}
