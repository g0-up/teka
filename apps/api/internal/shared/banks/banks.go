// Package banks is the static list of Vietnamese banks and wallets that take
// NAPAS 247 transfers, keyed by their 6-digit BIN. A center's transfer account
// stores the BIN so a payment QR (VietQR/EMVCo) can be built from it later
// without asking the owner again.
//
// The list was copied from the public VietQR bank list
// (https://api.vietqr.io/v2/banks) on 2026-12-19. The server never calls that
// service: update this file by hand when a bank merges or a BIN changes.
package banks

// Bank is one transfer destination: its NAPAS BIN, the short name people
// know it by, and its full legal name.
type Bank struct {
	BIN       string `json:"bin"`
	ShortName string `json:"short_name"`
	Name      string `json:"name"`
}

// list is sorted by ShortName, case-insensitively.
var list = []Bank{
	{BIN: "970425", ShortName: "ABBANK", Name: "Ngân hàng TMCP An Bình"},
	{BIN: "970416", ShortName: "ACB", Name: "Ngân hàng TMCP Á Châu"},
	{BIN: "970405", ShortName: "Agribank", Name: "Ngân hàng Nông nghiệp và Phát triển Nông thôn Việt Nam"},
	{BIN: "970409", ShortName: "BacABank", Name: "Ngân hàng TMCP Bắc Á"},
	{BIN: "971022", ShortName: "BaoKim", Name: "Công ty Cổ phần Thương mại Điện tử Bảo Kim"},
	{BIN: "970438", ShortName: "BaoVietBank", Name: "Ngân hàng TMCP Bảo Việt"},
	{BIN: "555666", ShortName: "BIDC", Name: "Ngân hàng Đầu Tư Và Phát Triển Campuchia - Chi nhánh Hà Nội"},
	{BIN: "970418", ShortName: "BIDV", Name: "Ngân hàng TMCP Đầu tư và Phát triển Việt Nam"},
	{BIN: "963666", ShortName: "BNP HCM", Name: "Ngân hàng BNP Paribas – Chi nhánh Thành phố Hồ Chí Minh"},
	{BIN: "963668", ShortName: "BNP HN", Name: "Ngân hàng BNP Paribas – Chi nhánh Hà Nội"},
	{BIN: "963688", ShortName: "BOCHK", Name: "Ngân hàng Bank of China (Hong Kong) Limited – Chi nhánh Hồ Chí Minh"},
	{BIN: "970465", ShortName: "BSP", Name: "Ngân hàng SinoPac - Chi nhánh Thành phố Hồ Chí Minh"},
	{BIN: "546034", ShortName: "CAKE", Name: "TMCP Việt Nam Thịnh Vượng - Ngân hàng số CAKE by VPBank"},
	{BIN: "970444", ShortName: "CBBank", Name: "Ngân hàng Thương mại trách nhiệm hữu hạn một thành viên Ngoại thương Công nghệ số (Vietcombank Neo Limited)"},
	{BIN: "422589", ShortName: "CIMB", Name: "Ngân hàng TNHH MTV CIMB Việt Nam"},
	{BIN: "533948", ShortName: "Citibank", Name: "Ngân hàng Citibank, N.A. - Chi nhánh Hà Nội"},
	{BIN: "970446", ShortName: "COOPBANK", Name: "Ngân hàng Hợp tác xã Việt Nam"},
	{BIN: "168999", ShortName: "CUBHCM", Name: "Ngân hàng Cathay United Bank – Chi nhánh Hồ Chí Minh"},
	{BIN: "796500", ShortName: "DBSBank", Name: "DBS Bank Ltd - Chi nhánh Thành phố Hồ Chí Minh"},
	{BIN: "963686", ShortName: "ESUN", Name: "Ngân hàng Thương mại TNHH E.SUN – Chi nhánh Đồng Nai (ESUNBANK)"},
	{BIN: "970431", ShortName: "Eximbank", Name: "Ngân hàng TMCP Xuất Nhập khẩu Việt Nam"},
	{BIN: "970408", ShortName: "GPBank", Name: "Ngân hàng Thương mại TNHH MTV Dầu Khí Toàn Cầu"},
	{BIN: "970437", ShortName: "HDBank", Name: "Ngân hàng TMCP Phát triển Thành phố Hồ Chí Minh"},
	{BIN: "970442", ShortName: "HongLeong", Name: "Ngân hàng TNHH MTV Hong Leong Việt Nam"},
	{BIN: "458761", ShortName: "HSBC", Name: "Ngân hàng TNHH MTV HSBC (Việt Nam)"},
	{BIN: "970456", ShortName: "IBKHCM", Name: "Ngân hàng Công nghiệp Hàn Quốc - Chi nhánh TP. Hồ Chí Minh"},
	{BIN: "970455", ShortName: "IBKHN", Name: "Ngân hàng Công nghiệp Hàn Quốc - Chi nhánh Hà Nội"},
	{BIN: "963669", ShortName: "ICBC", Name: "Ngân hàng Công thương Trung Quốc – Chi nhánh thành phố Hà Nội"},
	{BIN: "970434", ShortName: "IndovinaBank", Name: "Ngân hàng TNHH Indovina"},
	{BIN: "668888", ShortName: "KBank", Name: "Ngân hàng Đại chúng TNHH Kasikornbank"},
	{BIN: "970466", ShortName: "KEBHanaHCM", Name: "Ngân hàng KEB Hana – Chi nhánh Thành phố Hồ Chí Minh"},
	{BIN: "970467", ShortName: "KEBHANAHN", Name: "Ngân hàng KEB Hana – Chi nhánh Hà Nội"},
	{BIN: "970452", ShortName: "KienLongBank", Name: "Ngân hàng TMCP Kiên Long"},
	{BIN: "970463", ShortName: "KookminHCM", Name: "Ngân hàng Kookmin - Chi nhánh Thành phố Hồ Chí Minh"},
	{BIN: "970462", ShortName: "KookminHN", Name: "Ngân hàng Kookmin - Chi nhánh Hà Nội"},
	{BIN: "970449", ShortName: "LPBank", Name: "Ngân hàng TMCP Lộc Phát Việt Nam"},
	{BIN: "977777", ShortName: "MAFC", Name: "Công ty Tài chính TNHH MTV Mirae Asset (Việt Nam)"},
	{BIN: "970422", ShortName: "MBBank", Name: "Ngân hàng TMCP Quân đội"},
	{BIN: "970414", ShortName: "MBV", Name: "Ngân hàng TNHH MTV Việt Nam Hiện Đại"},
	{BIN: "971025", ShortName: "MoMo", Name: "CTCP Dịch Vụ Di Động Trực Tuyến"},
	{BIN: "970426", ShortName: "MSB", Name: "Ngân hàng TMCP Hàng Hải"},
	{BIN: "971032", ShortName: "MVAS", Name: "Trung tâm Dịch vụ số Mobifone – Chi nhánh Tổng Công ty viễn thông Mobifone"},
	{BIN: "970428", ShortName: "NamABank", Name: "Ngân hàng TMCP Nam Á"},
	{BIN: "970419", ShortName: "NCB", Name: "Ngân hàng TMCP Quốc Dân"},
	{BIN: "801011", ShortName: "Nonghyup", Name: "Ngân hàng Nonghyup - Chi nhánh Hà Nội"},
	{BIN: "970448", ShortName: "OCB", Name: "Ngân hàng TMCP Phương Đông"},
	{BIN: "970430", ShortName: "PGBank", Name: "Ngân hàng TMCP Thịnh vượng và Phát triển"},
	{BIN: "970439", ShortName: "PublicBank", Name: "Ngân hàng TNHH MTV Public Việt Nam"},
	{BIN: "970412", ShortName: "PVcomBank", Name: "Ngân hàng TMCP Đại Chúng Việt Nam"},
	{BIN: "971133", ShortName: "PVcomBank Pay", Name: "Ngân hàng số PVcomBank"},
	{BIN: "970403", ShortName: "Sacombank", Name: "Ngân hàng TMCP Sài Gòn Tài Lộc"},
	{BIN: "970400", ShortName: "SaigonBank", Name: "Ngân hàng TMCP Sài Gòn Công Thương"},
	{BIN: "970429", ShortName: "SCB", Name: "Ngân hàng TMCP Sài Gòn"},
	{BIN: "970440", ShortName: "SeABank", Name: "Ngân hàng TMCP Đông Nam Á"},
	{BIN: "970443", ShortName: "SHB", Name: "Ngân hàng TMCP Sài Gòn - Hà Nội"},
	{BIN: "970424", ShortName: "ShinhanBank", Name: "Ngân hàng TNHH MTV Shinhan Việt Nam"},
	{BIN: "970410", ShortName: "StandardChartered", Name: "Ngân hàng TNHH MTV Standard Chartered Bank Việt Nam"},
	{BIN: "970407", ShortName: "Techcombank", Name: "Ngân hàng TMCP Kỹ thương Việt Nam"},
	{BIN: "963388", ShortName: "Timo", Name: "Ngân hàng số Timo by Ban Viet Bank (Timo by Ban Viet Bank)"},
	{BIN: "963326", ShortName: "TNEX", Name: "TNEX by MSB"},
	{BIN: "970423", ShortName: "TPBank", Name: "Ngân hàng TMCP Tiên Phong"},
	{BIN: "546035", ShortName: "Ubank", Name: "TMCP Việt Nam Thịnh Vượng - Ngân hàng số Ubank by VPBank"},
	{BIN: "970458", ShortName: "UnitedOverseas", Name: "Ngân hàng United Overseas - Chi nhánh TP. Hồ Chí Minh"},
	{BIN: "999888", ShortName: "VBSP", Name: "Ngân hàng Chính sách Xã hội"},
	{BIN: "970441", ShortName: "VIB", Name: "Ngân hàng TMCP Quốc tế Việt Nam"},
	{BIN: "970427", ShortName: "VietABank", Name: "Ngân hàng TMCP Việt Á"},
	{BIN: "970433", ShortName: "VietBank", Name: "Ngân hàng TMCP Việt Nam Thương Tín"},
	{BIN: "970454", ShortName: "VietCapitalBank", Name: "Ngân hàng TMCP Bản Việt"},
	{BIN: "970436", ShortName: "Vietcombank", Name: "Ngân hàng TMCP Ngoại Thương Việt Nam"},
	{BIN: "970415", ShortName: "VietinBank", Name: "Ngân hàng TMCP Công thương Việt Nam"},
	{BIN: "971005", ShortName: "ViettelMoney", Name: "Tổng Công ty Dịch vụ số Viettel - Chi nhánh tập đoàn công nghiệp viễn thông Quân Đội"},
	{BIN: "970406", ShortName: "Vikki", Name: "Ngân hàng TNHH Một thành viên số Vikki"},
	{BIN: "971011", ShortName: "VNPTMoney", Name: "Trung tâm dịch vụ tài chính số VNPT- Chi nhánh Tổng công ty truyền thông (VNPT Fintech)"},
	{BIN: "970432", ShortName: "VPBank", Name: "Ngân hàng TMCP Việt Nam Thịnh Vượng"},
	{BIN: "970421", ShortName: "VRB", Name: "Ngân hàng Liên doanh Việt - Nga"},
	{BIN: "970457", ShortName: "Woori", Name: "Ngân hàng TNHH MTV Woori Việt Nam"},
	{BIN: "971101", ShortName: "ZaloPay", Name: "Ví điện tử ZaloPay"},
}

var byBIN = func() map[string]Bank {
	m := make(map[string]Bank, len(list))
	for _, b := range list {
		m[b.BIN] = b
	}
	return m
}()

// All returns every bank, sorted by short name. The slice is a copy.
func All() []Bank {
	out := make([]Bank, len(list))
	copy(out, list)
	return out
}

// ByBIN finds a bank by its 6-digit BIN.
func ByBIN(bin string) (Bank, bool) {
	b, ok := byBIN[bin]
	return b, ok
}
