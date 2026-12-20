package groupnotice

// DefaultCycleTemplate is the system template of a class billed by cycle.
// A line whose variable has no value leaves the notice: a first cycle has no
// previous-cycle line, a center with no transfer account no transfer line.
const DefaultCycleTemplate = `[THÔNG BÁO HỌC PHÍ THÁNG {thang_dot}]

❣️Lời đầu tiên, trung tâm chân thành cảm ơn sự tin tưởng và đồng hành của ba mẹ cùng các bạn học sinh trong thời gian vừa qua.

✅ Từ {dot_truoc_bat_dau} đến {dot_truoc_ket_thuc}, các con hoàn thành {dot_truoc_so_buoi} buổi học của đợt trước.
Ba mẹ xem lại lịch học của lớp tại: {link_lich_hoc}

📌 Từ {dot_bat_dau}, học phí của các con được tính cho {dot_so_buoi} buổi tiếp theo, theo lịch học cố định vào {lich_hoc} hằng tuần. Nếu không có buổi nghỉ phát sinh, đợt học dự kiến kết thúc vào {dot_du_kien_ket_thuc}.

📌 Ba mẹ vui lòng hoàn thành học phí trước ngày {han_dong}.
💳 Chuyển khoản: {chuyen_khoan}

Trung tâm cảm ơn @All ba mẹ và các bạn nhiều ạ!`

// DefaultPerSessionTemplate is the system template of a class billed per
// session, sent for one billing month. The due date has its own line so a
// center without a due day still announces the month.
const DefaultPerSessionTemplate = `[THÔNG BÁO HỌC PHÍ THÁNG {thang}]

Lớp {ten_lop} đã chốt học phí tháng {thang}.
📌 Ba mẹ vui lòng hoàn thành học phí trước ngày {han_dong}.
💳 Chuyển khoản: {chuyen_khoan}
Lịch học của lớp: {link_lich_hoc}

Trung tâm cảm ơn @All ba mẹ và các bạn nhiều ạ!`

// DefaultTemplate is the system template of model.
func DefaultTemplate(m Model) string {
	if m == ModelPerSession {
		return DefaultPerSessionTemplate
	}
	return DefaultCycleTemplate
}
