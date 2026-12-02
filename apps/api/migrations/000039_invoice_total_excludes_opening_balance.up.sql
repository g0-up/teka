-- Mỗi phiếu chỉ mang nợ của kỳ mình: total_due = current_charge +
-- adjustment_total. Trước đây số còn nợ của kỳ đóng gần nhất được chép vào
-- opening_balance của phiếu kỳ sau, nên cùng một khoản nợ nằm ở cả phiếu cũ
-- lẫn phiếu mới và bị đếm hai lần. Nợ kỳ trước giờ được tính live từ chính
-- các phiếu cũ, không chép nữa.
--
-- Giá trị cột opening_balance giữ nguyên: lệnh dựng lại phân bổ dùng nó để
-- tìm contact bị ảnh hưởng. Code không còn đọc hay ghi cột này; cột được
-- drop ở một release sau.
--
-- Sau khi đã dựng lại phân bổ theo mô hình mới, KHÔNG dùng migrate down:
-- down cộng opening_balance trở lại total_due trong khi phân bổ đã chuyển
-- sang phiếu cũ, nên số ra sẽ sai. Khi đó chỉ restore bản backup.

-- CHECK cũ không đặt tên trong baseline, nên tên tự sinh không được giả
-- định: tìm đúng constraint còn nhắc opening_balance và drop nó.
DO $$
DECLARE
    found_names text[];
BEGIN
    SELECT array_agg(conname)
    INTO found_names
    FROM pg_constraint
    WHERE conrelid = 'invoices'::regclass
      AND contype = 'c'
      AND pg_get_constraintdef(oid) LIKE '%opening_balance%';

    IF coalesce(array_length(found_names, 1), 0) <> 1 THEN
        RAISE EXCEPTION 'expected exactly one invoices CHECK on opening_balance, found %',
            coalesce(array_length(found_names, 1), 0);
    END IF;

    EXECUTE format('ALTER TABLE invoices DROP CONSTRAINT %I', found_names[1]);
END
$$;

-- Luật status dùng chung với billing (RecalcInvoiceTotals) và payments
-- (recalcInvoicePaidQuery): draft/void giữ nguyên; paid chỉ khi total_due > 0
-- và đã trả đủ; partially_paid khi đã trả một phần; còn lại issued. Phiếu chỉ
-- mang nợ chuyển (current 0, adj 0) về total_due = 0 và không bao giờ là paid.
UPDATE invoices
SET total_due = current_charge + adjustment_total,
    status = CASE
        WHEN status IN ('draft', 'void') THEN status
        WHEN paid_amount >= current_charge + adjustment_total
             AND current_charge + adjustment_total > 0 THEN 'paid'
        WHEN paid_amount > 0 THEN 'partially_paid'
        ELSE 'issued'
    END,
    updated_at = now()
WHERE opening_balance <> 0;

-- Luật cũ của billing đánh paid cả khi total_due <= 0 (đã thu rồi bị điều
-- chỉnh âm hết phần phí), kể cả ở phiếu không có opening_balance mà câu trên
-- bỏ qua. Áp cùng luật cho mọi phiếu đã phát hành còn lệch, để status lưu
-- trong DB khớp với luật mới ngay sau deploy thay vì chờ lần recalc kế tiếp.
UPDATE invoices
SET status = CASE
        WHEN paid_amount >= total_due AND total_due > 0 THEN 'paid'
        WHEN paid_amount > 0 THEN 'partially_paid'
        ELSE 'issued'
    END,
    updated_at = now()
WHERE status IN ('issued', 'partially_paid', 'paid')
  AND status <> CASE
        WHEN paid_amount >= total_due AND total_due > 0 THEN 'paid'
        WHEN paid_amount > 0 THEN 'partially_paid'
        ELSE 'issued'
    END;

ALTER TABLE invoices
    ADD CONSTRAINT invoices_total_due_check
    CHECK (total_due = current_charge + adjustment_total);
