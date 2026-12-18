// Thai names of order attempt statuses (data-model.md OrderAttempt.status).
export const STATUS_TH: Record<string, string> = {
  rejected: "ถูกปฏิเสธ",
  submitting: "กำลังส่ง",
  open: "รอจับคู่",
  partially_filled: "จับคู่บางส่วน",
  filled: "จับคู่ครบ",
  cancelled: "ยกเลิกแล้ว",
  failed: "Bitkub ปฏิเสธ",
  unknown: "ไม่ทราบผล",
  abandoned: "ผู้ใช้ปิดรายการ",
  simulated: "จำลอง",
  none: "ไม่มี",
};
