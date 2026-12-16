package classes

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"teka/apps/api/internal/shared/apperror"
	"teka/apps/api/internal/shared/authctx"
	"teka/apps/api/internal/shared/pagination"
	"teka/apps/api/internal/shared/response"
	"teka/apps/api/internal/shared/validation"
)

// listSorts whitelists the public sort keys for GET /classes.
var listSorts = map[string]string{
	"name":       "classes.name",
	"start_date": "classes.start_date",
	"created_at": "classes.created_at",
}

// Handler exposes the class and schedule endpoints.
type Handler struct {
	svc *Service
}

// NewHandler builds the classes handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// scope resolves the authenticated caller's center scope — the only
// sanctioned source of tenant identity; request bodies and paths never carry
// it.
func (h *Handler) scope(c *gin.Context) (authctx.Scope, bool) {
	sc, ok := authctx.ScopeFrom(c)
	if !ok {
		response.Err(c, apperror.Unauthorized("authentication required"))
		return authctx.Scope{}, false
	}
	return sc, true
}

// pathID parses one uuid path parameter, reading a malformed value as the
// named resource not existing.
func pathID(c *gin.Context, param, resource string) (uuid.UUID, bool) {
	parsed, err := uuid.Parse(c.Param(param))
	if err != nil {
		response.Err(c, apperror.NotFound(resource))
		return uuid.UUID{}, false
	}
	return parsed, true
}

// create registers a class with its weekly schedules in one transaction.
//
//	@Summary		Create class
//	@Description	Schedules are required — a class without a timetable generates no sessions. A blank code is generated; a code another live class in the center uses is refused with 409 CLASS_CODE_TAKEN.
//	@Tags			classes
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateClassRequest	true	"class fields with schedules"
//	@Success		201		{object}	response.Envelope{data=ClassResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}	"class code already taken"
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}	"validation failed"
//	@Security		BearerAuth
//	@Router			/classes [post]
func (h *Handler) create(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	var req CreateClassRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	class, err := h.svc.Create(c.Request.Context(), sc, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusCreated, FromModel(class))
}

// list returns a page of classes, active-only by default.
//
//	@Summary		List classes
//	@Description	status filters the list: active (default), archived, or all. The other filters combine with AND: q matches name or code, weekday/shift match a timetable row still in effect, tag matches one tag exactly, phase is derived from the dates, recruiting=true keeps the classes open for recruitment (flag on, not ended or archived).
//	@Tags			classes
//	@Produce		json
//	@Param			status		query		string	false	"active (default), archived, or all"
//	@Param			q			query		string	false	"substring of name or code, case-insensitive"
//	@Param			weekday		query		int		false	"0 (Sunday) to 6"
//	@Param			shift		query		string	false	"morning, afternoon, or evening"
//	@Param			tag			query		string	false	"exact tag"
//	@Param			phase		query		string	false	"upcoming, running, ended, or archived"
//	@Param			course_id	query		string	false	"only classes attached to this course"
//	@Param			recruiting	query		bool	false	"true: only classes open for recruitment"
//	@Param			page		query		int		false	"page number"
//	@Param			per_page	query		int		false	"page size (max 100)"
//	@Param			sort		query		string	false	"name, start_date, or created_at; - prefix for desc"
//	@Success		200			{object}	response.Envelope{data=[]ClassResponse,meta=response.Meta}
//	@Failure		401			{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422			{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes [get]
func (h *Handler) list(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	filter, ok := parseListFilter(c)
	if !ok {
		return
	}
	params := pagination.Parse(c, "name", listSorts)
	rows, roles, total, err := h.svc.ListReadable(c.Request.Context(), sc, filter, params)
	if err != nil {
		response.Err(c, err)
		return
	}
	counts, err := h.svc.StudentCounts(c.Request.Context(), sc, ClassIDs(rows))
	if err != nil {
		response.Err(c, err)
		return
	}
	out := make([]ClassResponse, 0, len(rows))
	for i := range rows {
		resp := FromModelWithRoles(&rows[i], roles[rows[i].ID])
		resp.StudentCount = int(counts[rows[i].ID])
		out = append(out, resp)
	}
	response.List(c, out, params.Meta(total))
}

// parseListFilter reads the list query parameters, answering 422 with one
// message per offending field when any enum or range is off. A typo in a
// filter must never fall through to the unfiltered list.
func parseListFilter(c *gin.Context) (ListFilter, bool) {
	filter := ListFilter{Q: strings.TrimSpace(c.Query("q")), Tag: c.Query("tag")}
	fields := map[string]string{}
	switch status := c.DefaultQuery("status", StatusActive); status {
	case StatusActive, StatusArchived:
		filter.Status = status
	case "all":
		// Status stays empty: every non-deleted class.
	default:
		fields["status"] = "must be one of: active, archived, all"
	}
	if raw := c.Query("weekday"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 16)
		if err != nil || n < 0 || n > 6 {
			fields["weekday"] = "must be an integer from 0 (Sunday) to 6"
		} else {
			weekday := int16(n)
			filter.Weekday = &weekday
		}
	}
	switch shift := c.Query("shift"); shift {
	case "", ShiftMorning, ShiftAfternoon, ShiftEvening:
		filter.Shift = shift
	default:
		fields["shift"] = "must be one of: morning, afternoon, evening"
	}
	switch phase := c.Query("phase"); phase {
	case "", PhaseUpcoming, PhaseRunning, PhaseEnded, PhaseArchived:
		filter.Phase = phase
	default:
		fields["phase"] = "must be one of: upcoming, running, ended, archived"
	}
	if raw := c.Query("course_id"); raw != "" {
		courseID, err := uuid.Parse(raw)
		if err != nil {
			fields["course_id"] = "must be a uuid"
		} else {
			filter.CourseID = &courseID
		}
	}
	filter.Recruiting = parseRecruiting(c, fields)
	if len(fields) > 0 {
		response.Err(c, apperror.Invalid("validation failed", fields))
		return ListFilter{}, false
	}
	return filter, true
}

// parseRecruiting reads the optional recruiting=true|false query flag;
// false and absent both mean "no recruiting filter". Anything else lands in
// fields so the caller answers 422 instead of silently listing everything.
func parseRecruiting(c *gin.Context, fields map[string]string) bool {
	switch c.Query("recruiting") {
	case "", "false":
		return false
	case "true":
		return true
	default:
		fields["recruiting"] = "must be true or false"
		return false
	}
}

// stats counts the caller's readable classes per phase.
//
//	@Summary		Class stats
//	@Description	Counts every class the caller can read, bucketed by phase on today, plus how many are recruiting. recruiting=true scopes every counter to the classes open for recruitment, as the list filter of the same name does.
//	@Tags			classes
//	@Produce		json
//	@Param			recruiting	query		bool	false	"true: count only classes open for recruitment"
//	@Success		200			{object}	response.Envelope{data=ClassStatsResponse}
//	@Failure		401			{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422			{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/stats [get]
func (h *Handler) stats(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	fields := map[string]string{}
	recruitingOnly := parseRecruiting(c, fields)
	if len(fields) > 0 {
		response.Err(c, apperror.Invalid("validation failed", fields))
		return
	}
	stats, err := h.svc.Stats(c.Request.Context(), sc, Today(), recruitingOnly)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, stats)
}

// availability reports which rooms and teachers are free for a set of
// requested weekly slots.
//
//	@Summary		Class availability
//	@Description	slot is repeatable, "<weekday 0-6>-<HH:MM>-<duration minutes>" (e.g. "1-08:00-90"). Rooms are the distinct non-empty rooms of live classes in the center; teachers are the active center members. A room or teacher is free only when no other live class's active schedule overlaps any requested slot on the same weekday; exclude_class_id leaves one class out of that check (the class being edited).
//	@Tags			classes
//	@Produce		json
//	@Param			slot				query		[]string	false	"repeatable, <weekday 0-6>-<HH:MM>-<duration minutes>"
//	@Param			exclude_class_id	query		string		false	"class id to leave out of the busy check"
//	@Success		200					{object}	response.Envelope{data=AvailabilityResponse}
//	@Failure		401					{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422					{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/availability [get]
func (h *Handler) availability(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	slots, excludeClassID, ok := parseAvailabilityQuery(c)
	if !ok {
		return
	}
	resp, err := h.svc.Availability(c.Request.Context(), sc, slots, excludeClassID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, resp)
}

// parseAvailabilityQuery reads the repeatable slot query values and the
// optional exclude_class_id, answering 422 on the first malformed value.
func parseAvailabilityQuery(c *gin.Context) ([]AvailabilitySlot, *uuid.UUID, bool) {
	slots, err := ParseAvailabilitySlots(c.QueryArray("slot"))
	if err != nil {
		response.Err(c, err)
		return nil, nil, false
	}
	var excludeClassID *uuid.UUID
	if raw := c.Query("exclude_class_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.Err(c, apperror.Invalid("validation failed",
				map[string]string{"exclude_class_id": "must be a uuid"}))
			return nil, nil, false
		}
		excludeClassID = &id
	}
	return slots, excludeClassID, true
}

// get returns one class with its schedules; archived classes remain
// retrievable.
//
//	@Summary		Get class
//	@Tags			classes
//	@Produce		json
//	@Param			id	path		string	true	"class id"
//	@Success		200	{object}	response.Envelope{data=ClassResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id} [get]
func (h *Handler) get(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	class, roles, err := h.svc.GetReadableWithRoles(c.Request.Context(), sc, classID)
	if err != nil {
		response.Err(c, err)
		return
	}
	counts, err := h.svc.StudentCounts(c.Request.Context(), sc, []uuid.UUID{classID})
	if err != nil {
		response.Err(c, err)
		return
	}
	placeholder, err := h.svc.TeacherAwaitsActivation(c.Request.Context(), sc, class.TeacherID)
	if err != nil {
		response.Err(c, err)
		return
	}
	resp := FromModelWithRoles(class, roles)
	resp.StudentCount = int(counts[classID])
	resp.TeacherPlaceholder = placeholder
	response.OK(c, http.StatusOK, resp)
}

// update edits the class's own fields.
//
//	@Summary		Update class
//	@Description	Edits name, dates, and default price (full replace); code, tags, recruiting and note are optional and keep their stored value when absent. Schedules and status have their own endpoints.
//	@Tags			classes
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"class id"
//	@Param			request	body		UpdateClassRequest	true	"class fields"
//	@Success		200		{object}	response.Envelope{data=ClassResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}	"class code already taken"
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id} [put]
func (h *Handler) update(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	var req UpdateClassRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	class, err := h.svc.Update(c.Request.Context(), sc, classID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, FromModel(class))
}

// archive marks the class archived — the normal end-of-term action.
//
//	@Summary		Archive class
//	@Description	Keeps the class in history and reports; use delete only for classes created by mistake.
//	@Tags			classes
//	@Produce		json
//	@Param			id	path		string	true	"class id"
//	@Success		200	{object}	response.Envelope{data=ClassResponse}
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/archive [post]
func (h *Handler) archive(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	class, err := h.svc.Archive(c.Request.Context(), sc, classID)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, FromModel(class))
}

// remove soft-deletes a class with no open enrollments.
//
//	@Summary		Delete class
//	@Description	Soft delete for mistakes; blocked with 409 while open enrollments exist — archive instead.
//	@Tags			classes
//	@Produce		json
//	@Param			id	path	string	true	"class id"
//	@Success		204
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409	{object}	response.Envelope{error=response.ErrorBody}	"open enrollments exist"
//	@Security		BearerAuth
//	@Router			/classes/{id} [delete]
func (h *Handler) remove(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), sc, classID); err != nil {
		response.Err(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// addSchedule appends a timetable row — the second half of close-and-replace.
//
//	@Summary		Add schedule row
//	@Description	Adds a weekly slot; effective_from defaults to the class start date.
//	@Tags			classes
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string			true	"class id"
//	@Param			request	body		ScheduleRequest	true	"schedule fields"
//	@Success		201		{object}	response.Envelope{data=ScheduleResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/schedules [post]
func (h *Handler) addSchedule(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	var req ScheduleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	schedule, err := h.svc.AddSchedule(c.Request.Context(), sc, classID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusCreated, FromSchedule(schedule))
}

// updateSchedule edits one timetable row in place.
//
//	@Summary		Update schedule row
//	@Description	For correcting a mistyped row or closing it via effective_to; real timetable changes should close the old row and add a new one.
//	@Tags			classes
//	@Accept			json
//	@Produce		json
//	@Param			id			path		string					true	"class id"
//	@Param			scheduleID	path		string					true	"schedule id"
//	@Param			request		body		UpdateScheduleRequest	true	"schedule fields"
//	@Success		200			{object}	response.Envelope{data=ScheduleResponse}
//	@Failure		401			{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404			{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422			{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/schedules/{scheduleID} [put]
func (h *Handler) updateSchedule(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	scheduleID, ok := pathID(c, "scheduleID", "schedule")
	if !ok {
		return
	}
	var req UpdateScheduleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	schedule, err := h.svc.UpdateSchedule(c.Request.Context(), sc, classID, scheduleID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, FromSchedule(schedule))
}

// removeSchedule soft-deletes a timetable row.
//
//	@Summary		Delete schedule row
//	@Tags			classes
//	@Produce		json
//	@Param			id			path	string	true	"class id"
//	@Param			scheduleID	path	string	true	"schedule id"
//	@Success		204
//	@Failure		401	{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404	{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/schedules/{scheduleID} [delete]
func (h *Handler) removeSchedule(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	scheduleID, ok := pathID(c, "scheduleID", "schedule")
	if !ok {
		return
	}
	if err := h.svc.DeleteSchedule(c.Request.Context(), sc, classID, scheduleID); err != nil {
		response.Err(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// updateTuition replaces the class's tuition setting and price.
//
//	@Summary		Set class tuition
//	@Description	Owner only. Sets how the class collects tuition: per_session (billed at the period close) or cycle (N sessions paid up front). A cycle needs session_count 1–60, due_days 0–60, remind_at with 1 ≤ remind_at < session_count, default_unit_price above 0 and a scheduled class (409 TUITION_CYCLE_NEEDS_SCHEDULE otherwise). For per_session the cycle fields are ignored and cleared. Saving creates no cycle and no invoice. Switching a class with cycles from cycle to per_session freezes its cycle chain (coverage up to the last cycle's last session) and is refused with 409 CYCLE_RUNNING while the latest cycle has sessions left, or 409 CYCLE_CLOSED_MONTH (details.dates) while a closed month holds a session after that coverage. When open enrollments are priced other than default_unit_price the switch needs enrollment_price_mode, else 422 ENROLLMENT_PRICE_MODE_REQUIRED with the enrollments in details. GET /classes/{id}/tuition/switch-preview answers all of this ahead.
//	@Tags			classes
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"class id"
//	@Param			request	body		UpdateTuitionRequest	true	"tuition setting"
//	@Success		200		{object}	response.Envelope{data=ClassResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		403		{object}	response.Envelope{error=response.ErrorBody}	"not the center owner"
//	@Failure		404		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		409		{object}	response.Envelope{error=response.ErrorBody}	"cycle tuition on a self-paced class, or a switch from cycle refused"
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/tuition [put]
func (h *Handler) updateTuition(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	var req UpdateTuitionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	class, err := h.svc.UpdateTuition(c.Request.Context(), sc, classID, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, FromModel(class))
}

// previewTuition previews the next cycle of a stored class.
//
//	@Summary		Preview class tuition cycle
//	@Description	Read-only. Each query value overrides the stored setting; default_unit_price falls back to the class price. The cycle starts on the first counted session on or after the later of the class start and the class teacher's today. Cancelled sessions are not counted; makeup sessions are. Fewer counted dates than session_count returns status schedule_too_short with available_sessions, not an error.
//	@Tags			classes
//	@Produce		json
//	@Param			id					path		string	true	"class id"
//	@Param			session_count		query		int		false	"sessions per cycle, 1–60"
//	@Param			default_unit_price	query		int		false	"price per session in đồng, above 0"
//	@Param			due_days			query		int		false	"days after the first session, 0–60"
//	@Param			remind_at			query		int		false	"remaining sessions that prompt the next cycle, 1 ≤ remind_at < session_count"
//	@Success		200					{object}	response.Envelope{data=TuitionPreviewResponse}
//	@Failure		401					{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		404					{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422					{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/{id}/tuition-preview [get]
func (h *Handler) previewTuition(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	classID, ok := pathID(c, "id", "class")
	if !ok {
		return
	}
	var q TuitionPreviewQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Err(c, apperror.Invalid("validation failed",
			map[string]string{"query": "session_count, default_unit_price, due_days and remind_at must be integers"}))
		return
	}
	preview, err := h.svc.PreviewTuition(c.Request.Context(), sc, classID, q)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, preview)
}

// previewDraftTuition previews the first cycle of a class not saved yet.
//
//	@Summary		Preview tuition cycle for a new class
//	@Description	Read-only, for the create-class form: the cycle is projected from the body's start/end dates and weekly schedules, starting on the later of start_date and the caller's today. Same result shape and rules as GET /classes/{id}/tuition-preview; session_count and default_unit_price are required here.
//	@Tags			classes
//	@Accept			json
//	@Produce		json
//	@Param			request	body		DraftTuitionPreviewRequest	true	"draft class timetable and tuition"
//	@Success		200		{object}	response.Envelope{data=TuitionPreviewResponse}
//	@Failure		401		{object}	response.Envelope{error=response.ErrorBody}
//	@Failure		422		{object}	response.Envelope{error=response.ErrorBody}
//	@Security		BearerAuth
//	@Router			/classes/tuition-preview [post]
func (h *Handler) previewDraftTuition(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	var req DraftTuitionPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Err(c, validation.BindError(err))
		return
	}
	preview, err := h.svc.PreviewDraftTuition(c.Request.Context(), sc, req)
	if err != nil {
		response.Err(c, err)
		return
	}
	response.OK(c, http.StatusOK, preview)
}
