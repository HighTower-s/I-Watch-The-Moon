// Package thai is the one table of user-facing Thai text (Principle XIV). Codes are English.
package thai

// AbandonConfirmation is the text the user must confirm before an unknown attempt is abandoned
// (contracts/http-api.md, POST /api/attempts/{id}/resolve).
const AbandonConfirmation = "ฉันตรวจสอบในแอป Bitkub แล้ว และไม่พบคำสั่งนี้"

// BitkubCodes are the Bitkub error codes the app maps; the table key is "bitkub_<n>".
var BitkubCodes = []string{"3", "5", "6", "8", "11", "13", "14", "15", "18", "21", "52", "55", "56", "57", "90"}

var messages = map[string]string{
	// Risk guard reasons (one per domain.Check, plus the two liquidity reasons).
	// "kill_switch" is the recorded risk check; "kill_switch_on" (below) is the API error for /api/preview and /api/orders.
	"kill_switch":        "สวิตช์ฉุกเฉินเปิดอยู่ จึงไม่สั่งซื้อ",
	"budget":             "เกินงบประมาณของรอบนี้",
	"per_order_max":      "เกินวงเงินสูงสุดต่อคำสั่ง",
	"max_orders":         "ครบจำนวนคำสั่งสูงสุดของรอบนี้แล้ว",
	"min_order":          "ต่ำกว่ามูลค่าขั้นต่ำของคำสั่งที่ Bitkub กำหนด",
	"balance":            "ยอดคงเหลือที่ใช้ได้ไม่พอ",
	"duplicate_inflight": "มีคำสั่งเหรียญและฝั่งเดียวกันที่ยังไม่เสร็จสิ้น",
	"fresh_data":         "ข้อมูลตลาดเก่าเกินไป",
	"tradable":           "เหรียญนี้ไม่เปิดให้ซื้อขายในขณะนี้",
	"liquidity":          "สภาพคล่องของเหรียญนี้ไม่พอ",
	"liquidity_spread":   "ส่วนต่างราคาซื้อขายกว้างเกินไป",
	"liquidity_volume":   "มูลค่าการซื้อขาย 24 ชั่วโมงต่ำเกินไป",
	"reconciled":         "มีคำสั่งที่ยังไม่ได้ตรวจสอบกับ Bitkub จึงยังไม่สั่งซื้อ",
	"data_error":         "อ่านข้อมูลไม่สำเร็จ จึงไม่สั่งซื้อเพื่อความปลอดภัย",

	// Bitkub v3 error codes.
	"bitkub_3":     "API key ไม่ถูกต้อง",
	"bitkub_5":     "IP นี้ไม่ได้รับอนุญาตใน API key (ตรวจ IP whitelist)",
	"bitkub_6":     "ลายเซ็นไม่ถูกต้อง (ตรวจ API secret)",
	"bitkub_8":     "เวลาของคำขอไม่ถูกต้อง",
	"bitkub_11":    "สัญลักษณ์เหรียญไม่ถูกต้อง",
	"bitkub_13":    "ราคาที่ระบุไม่ถูกต้อง",
	"bitkub_14":    "ราคาที่ระบุไม่ถูกต้อง",
	"bitkub_15":    "จำนวนเงินน้อยเกินไป",
	"bitkub_18":    "ยอดคงเหลือไม่พอ",
	"bitkub_21":    "ยกเลิกคำสั่งนี้ไม่ได้",
	"bitkub_52":    "API key นี้ไม่มีสิทธิ์ที่จำเป็น",
	"bitkub_55":    "Bitkub อยู่ในโหมดยกเลิกคำสั่งเท่านั้น",
	"bitkub_56":    "Bitkub ระงับการซื้อชั่วคราว",
	"bitkub_57":    "Bitkub ระงับการขายชั่วคราว",
	"bitkub_90":    "เซิร์ฟเวอร์ Bitkub ขัดข้อง",
	"rate_limited": "ส่งคำขอถี่เกินไป Bitkub บล็อกชั่วคราว 30 วินาที",

	// Order outcomes and refusals.
	"not_abandonable":                 "ปิดรายการได้เฉพาะคำสั่งที่ไม่ทราบผลเท่านั้น",
	"user_abandoned":                  "ผู้ใช้ยืนยันว่าไม่พบคำสั่งนี้ใน Bitkub และปิดรายการแล้ว",
	"mismatch_status_differs":         "สถานะในแอปไม่ตรงกับ Bitkub (ใช้ของ Bitkub)",
	"mismatch_unknown_on_bitkub":      "พบคำสั่งใน Bitkub ที่ไม่ได้สร้างจากแอปนี้",
	"mismatch_missing_on_bitkub":      "ไม่พบคำสั่งนี้ใน Bitkub",
	"mismatch_appeared_after_abandon": "คำสั่งที่ปิดรายการไปแล้วกลับพบใน Bitkub (ใช้ของ Bitkub)",
	"uncertain":                       "ไม่ทราบผลของคำสั่ง ระบบจะไม่ส่งซ้ำ กรุณารอการตรวจสอบกับ Bitkub",
	"not_connected":                   "ยังไม่ได้เชื่อมต่อ Bitkub",
	"kill_switch_on":                  "สวิตช์ฉุกเฉินเปิดอยู่ ไม่รับคำสั่งใหม่",
	"price_moved":                     "ราคาเปลี่ยนไปจากที่แสดง กรุณาดูตัวอย่างอีกครั้ง",
	"preview_expired":                 "ตัวอย่างคำสั่งหมดอายุ กรุณาดูตัวอย่างอีกครั้ง",
	"no_withdraw_unconfirmed":         "ต้องยืนยันว่า API key นี้ไม่มีสิทธิ์ถอนเงิน",
	"invalid_session":                 "งบประมาณ วงเงินต่อคำสั่ง หรือจำนวนคำสั่งไม่ถูกต้อง",
	"confirm_required":                "ต้องยืนยันก่อนดำเนินการ",

	"bad_request":       "ข้อมูลที่ส่งมาไม่ถูกต้อง",
	"verify_failed":     "ตรวจสอบกับ Bitkub ไม่สำเร็จ กรุณาลองใหม่",
	"already_connected": "เชื่อมต่ออยู่แล้ว กรุณาตัดการเชื่อมต่อก่อน",

	// Localhost guard (403).
	"bad_host":   "โฮสต์ของคำขอไม่ได้รับอนุญาต",
	"bad_origin": "ต้นทางของคำขอไม่ได้รับอนุญาต",
	"bad_token":  "โทเค็นของหน้าเว็บไม่ถูกต้อง กรุณาโหลดหน้าใหม่",
}

// Text returns the Thai text for code. ok is false for an unknown code.
func Text(code string) (string, bool) {
	s, ok := messages[code]
	return s, ok
}

// Must returns the Thai text, or a generic Thai fallback so the UI never shows an English code.
func Must(code string) string {
	if s, ok := messages[code]; ok {
		return s
	}
	return "เกิดข้อผิดพลาดที่ไม่คาดคิด"
}
