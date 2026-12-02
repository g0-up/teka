-- Vô hiệu vĩnh viễn mọi link phiếu công khai đã phát. token_hash cũ là
-- sha256 của một token HMAC tất định (tính lại được từ id phiếu và khoá
-- STATEMENTS_TOKEN_KEY), nên chỉ gỡ route thì một lần revert code sẽ làm
-- mọi link cũ sống lại. Ghi đè bằng giá trị ngẫu nhiên không suy ra được từ
-- id: không còn hàm nào tái tạo được hash này, kể cả khi khôi phục code cũ.
--
-- Cột vẫn NOT NULL và unique (uq_statements_token); 256 bit ngẫu nhiên mỗi
-- dòng nên không có va chạm thực tế.
UPDATE statements
SET token_hash = sha256(convert_to(gen_random_uuid()::text || gen_random_uuid()::text, 'UTF8'));
