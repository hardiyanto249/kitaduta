package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"kitadutazakat/internal/security"
	"kitadutazakat/internal/service"
)

const (
	sessionCookieName   = "kitaduta_session"
	cookieSentinelToken = "__cookie__"
)

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if idx := strings.Index(proto, ","); idx >= 0 {
		proto = strings.TrimSpace(proto[:idx])
	}
	return strings.EqualFold(proto, "https")
}

func readSessionCookie(r *http.Request) string {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c == nil {
		return ""
	}
	return strings.TrimSpace(c.Value)
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	tok := strings.TrimSpace(token)
	if tok == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(security.SessionTTL.Seconds()),
		Expires:  time.Now().Add(security.SessionTTL),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func resolveRPCToken(r *http.Request, args []json.RawMessage) (string, bool) {
	argToken, _ := decodeArg[string](args, 0)
	argToken = strings.TrimSpace(argToken)
	if argToken != "" && argToken != cookieSentinelToken {
		return argToken, false
	}
	if cookieToken := readSessionCookie(r); cookieToken != "" {
		return cookieToken, true
	}
	return "", false
}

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
	token, tokenFromCookie := resolveRPCToken(r, args)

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
		if err == nil {
			if m, ok := res.(map[string]any); ok {
				if okLogin, _ := m["success"].(bool); okLogin {
					if tok, _ := m["sessionToken"].(string); strings.TrimSpace(tok) != "" {
						setSessionCookie(w, r, tok)
						delete(m, "sessionToken")
					}
				}
			}
		}

	case "restoreSession":
		if token == "" {
			res = map[string]any{"authenticated": false}
		} else {
			res, err = h.Svc.RestoreSession(ctx, token)
			if err == nil {
				if m, ok := res.(map[string]any); ok {
					if auth, _ := m["authenticated"].(bool); auth {
						setSessionCookie(w, r, token)
					} else if tokenFromCookie {
						clearSessionCookie(w, r)
					}
				}
			}
		}

	case "destroySessionToken":
		res, err = h.Svc.DestroySessionToken(ctx, token)
		clearSessionCookie(w, r)

	case "getMemberSessionData":
		res, err = h.Svc.GetMemberSessionData(ctx, token)

	case "changeMemberPin":
		oldPin, _ := decodeArg[string](args, 1)
		newPin, _ := decodeArg[string](args, 2)
		res, err = h.Svc.ChangeMemberPin(ctx, token, oldPin, newPin)

	case "getAdminDashboardData":
		reqScope, _ := decodeArg[string](args, 1)
		res, err = h.Svc.GetAdminDashboardData(ctx, token, reqScope)

	case "addSinglePenghimpunan":
		var form service.SinglePenghimpunanForm
		if form, err = decodeArg[service.SinglePenghimpunanForm](args, 1); err == nil {
			res, err = h.Svc.AddSinglePenghimpunan(ctx, token, form)
		}

	case "importRekapBatch":
		lembaga, _ := decodeArg[string](args, 1)
		var rows []service.ImportRekapRow
		if rows, err = decodeArg[[]service.ImportRekapRow](args, 2); err == nil {
			sendWa, _ := decodeArg[bool](args, 3)
			daerah, _ := decodeArg[string](args, 4)
			importMode, _ := decodeArg[string](args, 5)
			res, err = h.Svc.ImportRekapBatch(ctx, token, lembaga, rows, sendWa, daerah, importMode)
		}

	case "rollbackImportBatch":
		batchId, _ := decodeArg[string](args, 1)
		res, err = h.Svc.RollbackImportBatch(ctx, token, batchId)

	case "addMember":
		var form service.MemberForm
		if form, err = decodeArg[service.MemberForm](args, 1); err == nil {
			res, err = h.Svc.AddMember(ctx, token, form)
		}

	case "importMembersBatch":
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
		var form service.MemberForm
		if form, err = decodeArg[service.MemberForm](args, 1); err == nil {
			res, err = h.Svc.UpdateMember(ctx, token, form)
		}

	case "deleteMember":
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.DeleteMember(ctx, token, rowIndex)

	case "resetMemberPinByAdmin":
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.ResetMemberPinByAdmin(ctx, token, rowIndex)

	case "sendSingleMemberCapaianWa":
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.SendSingleMemberCapaianWa(ctx, token, rowIndex)

	case "sendMemberAccountInfo":
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.SendMemberAccountInfo(ctx, token, rowIndex)

	case "sendManualBlastToAll":
		res, err = h.Svc.SendManualBlastToAll(ctx, token)

	case "approveApplicant":
		var payload service.ApproveApplicantPayload
		if payload, err = decodeArg[service.ApproveApplicantPayload](args, 1); err == nil {
			res, err = h.Svc.ApproveApplicant(ctx, token, payload)
		}

	case "rejectApplicant":
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.RejectApplicant(ctx, token, rowIndex)

	case "addLembaga":
		var form service.LembagaForm
		if form, err = decodeArg[service.LembagaForm](args, 1); err == nil {
			res, err = h.Svc.AddLembaga(ctx, token, form)
		}

	case "updateLembaga":
		var form service.LembagaForm
		if form, err = decodeArg[service.LembagaForm](args, 1); err == nil {
			res, err = h.Svc.UpdateLembaga(ctx, token, form)
		}

	case "deleteLembaga":
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.DeleteLembaga(ctx, token, rowIndex)

	case "saveSystemSettings":
		var form service.SaveSettingsForm
		if form, err = decodeArg[service.SaveSettingsForm](args, 1); err == nil {
			res, err = h.Svc.SaveSystemSettings(ctx, token, form)
		}

	case "saveDaerahSettings":
		var form service.SaveDaerahSettingsForm
		if form, err = decodeArg[service.SaveDaerahSettingsForm](args, 1); err == nil {
			res, err = h.Svc.SaveDaerahSettings(ctx, token, form)
		}

	case "testOutboundApi":
		daerah, _ := decodeArg[string](args, 1)
		res, err = h.Svc.TestOutboundApi(ctx, token, daerah)

	case "syncHakDaerahNow":
		daerah, _ := decodeArg[string](args, 1)
		res, err = h.Svc.SyncHakDaerahNow(ctx, token, daerah)

	case "addJenisPenghimpunan":
		var form service.JenisForm
		if form, err = decodeArg[service.JenisForm](args, 1); err == nil {
			res, err = h.Svc.AddJenisPenghimpunan(ctx, token, form)
		}

	case "updateJenisPenghimpunan":
		var form service.JenisForm
		if form, err = decodeArg[service.JenisForm](args, 1); err == nil {
			res, err = h.Svc.UpdateJenisPenghimpunan(ctx, token, form)
		}

	case "toggleJenisVisible":
		id := decodeInt64Arg(args, 1)
		visible, _ := decodeArg[bool](args, 2)
		res, err = h.Svc.ToggleJenisVisible(ctx, token, id, visible)

	case "deleteJenisPenghimpunan":
		id := decodeInt64Arg(args, 1)
		res, err = h.Svc.DeleteJenisPenghimpunan(ctx, token, id)

	case "saveTargetDaerahConfig":
		var items []service.TargetDaerahFormItem
		if items, err = decodeArg[[]service.TargetDaerahFormItem](args, 1); err == nil {
			res, err = h.Svc.SaveTargetDaerahConfig(ctx, token, items)
		}

	case "testSendWa":
		targetPhone, _ := decodeArg[string](args, 1)
		res, err = h.Svc.TestSendWa(ctx, token, targetPhone)

	case "saveWaGatewayDaerah":
		var form service.SaveWaGatewayDaerahForm
		if form, err = decodeArg[service.SaveWaGatewayDaerahForm](args, 1); err == nil {
			res, err = h.Svc.SaveWaGatewayDaerah(ctx, token, form)
		}

	case "testSendWaDaerah":
		daerah, _ := decodeArg[string](args, 1)
		targetPhone, _ := decodeArg[string](args, 2)
		res, err = h.Svc.TestSendWaDaerah(ctx, token, daerah, targetPhone)

	case "addAdmin":
		var form service.AdminForm
		if form, err = decodeArg[service.AdminForm](args, 1); err == nil {
			res, err = h.Svc.AddAdmin(ctx, token, form)
		}

	case "updateAdmin":
		var form service.AdminForm
		if form, err = decodeArg[service.AdminForm](args, 1); err == nil {
			res, err = h.Svc.UpdateAdmin(ctx, token, form)
		}

	case "deleteAdmin":
		rowIndex := decodeInt64Arg(args, 1)
		res, err = h.Svc.DeleteAdmin(ctx, token, rowIndex)

	case "getHarfaSyncConfig":
		res, err = h.Svc.GetHarfaSyncConfig(ctx, token)

	case "saveHarfaSyncConfig":
		var form service.HarfaSyncConfigForm
		if form, err = decodeArg[service.HarfaSyncConfigForm](args, 1); err == nil {
			res, err = h.Svc.SaveHarfaSyncConfig(ctx, token, form)
		}

	case "testHarfaPing":
		res, err = h.Svc.TestHarfaPing(ctx, token)

	case "runHarfaSyncNow":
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
			if tokenFromCookie && strings.Contains(err.Error(), "tidak valid atau telah berakhir") {
				clearSessionCookie(w, r)
			}
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}

	// Sliding expiration cookie refresh for valid authenticated RPCs
	if tokenFromCookie && token != "" && method != "destroySessionToken" && method != "restoreSession" && method != "loginUser" && method != "getPublicInitData" && method != "submitPendaftaranDuta" && method != "requestForgotPin" {
		setSessionCookie(w, r, token)
	}

	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}
