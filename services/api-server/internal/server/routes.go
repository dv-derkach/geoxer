package server

import (
	"net/http"

	"geoxer/services/api-server/internal/maps"
)

// routes — все пути контракта openapi.yaml (префикс /api), API приложения
// (/api/app), служебные пути демо-режима (/api/dev) и карта (/map/).
func (s *Server) routes(mux *http.ServeMux) {
	pub := func(p string, fn handler) { mux.Handle(p, s.h(false, fn)) }
	auth := func(p string, fn handler) { mux.Handle(p, s.h(true, fn)) }

	pub("GET /api/server", s.hServer)
	pub("POST /api/auth/login", s.hLogin)
	pub("POST /api/auth/logout", s.hLogout)
	auth("GET /api/auth/session", s.hSession)
	pub("POST /api/auth/password-reset", s.hResetRequest)
	pub("GET /api/auth/password-reset/{token}", s.hResetCheck)
	pub("POST /api/auth/password-reset/{token}", s.hResetConfirm)
	pub("GET /api/registrations/check-name", s.hCheckName)
	pub("POST /api/registrations", s.hRegister)
	pub("GET /api/registrations/{token}", s.hRegistrationGet)
	pub("POST /api/registrations/{token}", s.hRegistrationConfirm)
	pub("GET /api/invitations/{token}", s.hInvitationGet)
	pub("POST /api/invitations/{token}/accept", s.hInvitationAccept)

	auth("GET /api/me", s.hMe)
	auth("PATCH /api/me", s.hMePatch)
	auth("POST /api/me/password", s.hMePassword)

	auth("GET /api/orgs/{orgId}", s.hOrgGet)
	auth("PATCH /api/orgs/{orgId}", s.hOrgPatch)
	auth("DELETE /api/orgs/{orgId}", s.hOrgDelete)
	auth("GET /api/orgs/{orgId}/deletion-impact", s.hOrgImpact)

	auth("GET /api/orgs/{orgId}/bases", s.hBases)
	auth("POST /api/orgs/{orgId}/bases", s.hBaseCreate)
	auth("PATCH /api/orgs/{orgId}/bases/{baseId}", s.hBasePatch)
	auth("DELETE /api/orgs/{orgId}/bases/{baseId}", s.hBaseDelete)

	auth("GET /api/orgs/{orgId}/members", s.hMembers)
	auth("PATCH /api/orgs/{orgId}/members/{userId}", s.hMemberPatch)
	auth("DELETE /api/orgs/{orgId}/members/{userId}", s.hMemberDelete)
	auth("POST /api/orgs/{orgId}/members/{userId}/password-reset", s.hMemberReset)
	auth("POST /api/orgs/{orgId}/invitations", s.hInvite)
	auth("POST /api/orgs/{orgId}/invitations/{invId}/resend", s.hInviteResend)
	auth("DELETE /api/orgs/{orgId}/invitations/{invId}", s.hInviteRevoke)

	auth("GET /api/geocode", s.hGeocode)
	auth("GET /api/geocode/reverse", s.hReverse)

	auth("GET /api/orgs/{orgId}/orders", s.hOrders)
	auth("POST /api/orgs/{orgId}/orders", s.hOrderCreate)
	auth("GET /api/orgs/{orgId}/orders/{orderId}", s.hOrder)
	auth("PATCH /api/orgs/{orgId}/orders/{orderId}", s.hOrderPatch)
	auth("POST /api/orgs/{orgId}/orders/{orderId}/cancel", s.hOrderCancel)

	auth("GET /api/orgs/{orgId}/shifts", s.hShifts)
	auth("POST /api/orgs/{orgId}/shifts", s.hShiftCreate)
	auth("GET /api/orgs/{orgId}/shifts/{shiftId}", s.hShift)
	auth("PATCH /api/orgs/{orgId}/shifts/{shiftId}", s.hShiftPatch)
	auth("DELETE /api/orgs/{orgId}/shifts/{shiftId}", s.hShiftDelete)
	auth("GET /api/orgs/{orgId}/shifts/{shiftId}/assignees", s.hShiftAssignees)
	auth("PUT /api/orgs/{orgId}/shifts/{shiftId}/assignee", s.hShiftAssignee)
	auth("POST /api/orgs/{orgId}/shifts/{shiftId}/orders", s.hShiftAddOrders)
	auth("DELETE /api/orgs/{orgId}/shifts/{shiftId}/orders/{orderId}", s.hShiftRemoveOrder)
	auth("POST /api/orgs/{orgId}/shifts/{shiftId}/calculate", s.hShiftCalculate)
	auth("POST /api/orgs/{orgId}/shifts/{shiftId}/send", s.hShiftSend)
	auth("POST /api/orgs/{orgId}/shifts/{shiftId}/return", s.hShiftReturn)
	auth("POST /api/orgs/{orgId}/shifts/{shiftId}/cancel", s.hShiftCancel)
	auth("POST /api/orgs/{orgId}/shifts/{shiftId}/deviations/{devId}/ack", s.hDeviationAck)

	auth("GET /api/orgs/{orgId}/live", s.hLive)
	mux.HandleFunc("GET /api/orgs/{orgId}/live/stream", s.hStream)
	auth("POST /api/orgs/{orgId}/alerts/{alertId}/ack", s.hAlertAck)

	// Мобильное приложение сотрудника.
	auth("GET /api/app/shifts", s.hAppShifts)
	auth("GET /api/app/orgs/{orgId}/shifts/{shiftId}", s.hAppShift)
	auth("POST /api/app/orgs/{orgId}/shifts/{shiftId}/start", s.hAppStart)
	auth("POST /api/app/orgs/{orgId}/shifts/{shiftId}/points", s.hAppPoints)
	auth("POST /api/app/orgs/{orgId}/shifts/{shiftId}/orders/{orderId}/complete", s.hAppComplete)
	auth("POST /api/app/orgs/{orgId}/shifts/{shiftId}/recalculate", s.hAppRecalculate)
	auth("POST /api/app/orgs/{orgId}/shifts/{shiftId}/finish", s.hAppFinish)

	if s.cfg.Demo {
		pub("GET /api/dev/mailbox", func(c *reqCtx) any { return M{"items": s.mail.Mailbox()} })
		pub("GET /api/dev/clock", func(c *reqCtx) any { return M{"now": isoT(s.clock.Now()), "speed": s.clock.Speed()} })
	}
	// Карта: стиль, тайлы PMTiles, шрифты подписей.
	mux.Handle("GET /map/", maps.Handler(s.cfg.MapDir))

	pub("/api/", func(c *reqCtx) any {
		fail(404, "not_found", "Нет такого метода API")
		return nil
	})
}
