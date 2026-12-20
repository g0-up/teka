// Package groupnotice renders the tuition notice a class's owner posts in the
// class's Zalo group, and stores its templates. A notice is one message for a
// whole class: no variable reads a student, a contact, an invoice amount, a
// payment or a balance, so no template can leak a family's data.
package groupnotice

import (
	"slices"

	"teka/apps/api/internal/features/classes"
)

// MaxNoticeUnits caps a template and a rendered notice, counted in UTF-16 code
// units: the unit of Zalo's mention offsets and of the editor's string length.
const MaxNoticeUnits = 2000

// Model is the billing model a template is written for, matching
// classes.tuition_model.
type Model string

// The two billing models.
const (
	ModelCycle      Model = classes.TuitionCycle
	ModelPerSession Model = classes.TuitionPerSession
)

// Models lists every model in display order.
var Models = []Model{ModelCycle, ModelPerSession}

// ParseModel accepts the wire name of a model.
func ParseModel(s string) (Model, bool) {
	switch Model(s) {
	case ModelCycle, ModelPerSession:
		return Model(s), true
	}
	return "", false
}

// Variable keys a template may hold as {key}.
const (
	KeyTenLop           = "ten_lop"
	KeyMaLop            = "ma_lop"
	KeyLichHoc          = "lich_hoc"
	KeyHanDong          = "han_dong"
	KeyChuyenKhoan      = "chuyen_khoan"
	KeyLinkLichHoc      = "link_lich_hoc"
	KeyDotSo            = "dot_so"
	KeyDotSoBuoi        = "dot_so_buoi"
	KeyDotBatDau        = "dot_bat_dau"
	KeyDotDuKienKetThuc = "dot_du_kien_ket_thuc"
	KeyThangDot         = "thang_dot"
	KeyHocPhiDot        = "hoc_phi_dot"
	KeyDotTruocSoBuoi   = "dot_truoc_so_buoi"
	KeyDotTruocBatDau   = "dot_truoc_bat_dau"
	KeyDotTruocKetThuc  = "dot_truoc_ket_thuc"
	KeyThang            = "thang"
)

// Variable is one entry of the editor's variable chips.
type Variable struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

var sharedVariables = []Variable{
	{KeyTenLop, "Tên lớp"},
	{KeyMaLop, "Mã lớp"},
	{KeyLichHoc, "Lịch học"},
	{KeyHanDong, "Hạn đóng học phí"},
	{KeyChuyenKhoan, "Thông tin chuyển khoản"},
	{KeyLinkLichHoc, "Link lịch học"},
}

var cycleVariables = []Variable{
	{KeyDotSo, "Số thứ tự đợt"},
	{KeyDotSoBuoi, "Số buổi của đợt"},
	{KeyDotBatDau, "Ngày bắt đầu đợt"},
	{KeyDotDuKienKetThuc, "Ngày dự kiến kết thúc đợt"},
	{KeyThangDot, "Các tháng của đợt"},
	{KeyHocPhiDot, "Học phí đợt (học phí chuẩn)"},
	{KeyDotTruocSoBuoi, "Số buổi đợt trước"},
	{KeyDotTruocBatDau, "Ngày bắt đầu đợt trước"},
	{KeyDotTruocKetThuc, "Ngày kết thúc đợt trước"},
}

var perSessionVariables = []Variable{
	{KeyThang, "Tháng"},
}

// Catalog lists the variables a template of model may use, shared ones
// first. The slice is a fresh copy.
func Catalog(m Model) []Variable {
	own := modelVariables(m)
	out := make([]Variable, 0, len(sharedVariables)+len(own))
	out = append(out, sharedVariables...)
	return append(out, own...)
}

// modelVariables is the variables only a template of model may use.
func modelVariables(m Model) []Variable {
	if m == ModelPerSession {
		return perSessionVariables
	}
	return cycleVariables
}

// modelOnly reports the one model a key belongs to; ok is false for a shared
// key and for an unknown one.
func modelOnly(key string) (Model, bool) {
	switch {
	case hasKey(cycleVariables, key):
		return ModelCycle, true
	case hasKey(perSessionVariables, key):
		return ModelPerSession, true
	}
	return "", false
}

func allowed(m Model, key string) bool {
	return hasKey(sharedVariables, key) || hasKey(modelVariables(m), key)
}

func hasKey(vars []Variable, key string) bool {
	return slices.ContainsFunc(vars, func(v Variable) bool { return v.Key == key })
}
