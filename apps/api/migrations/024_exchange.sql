-- Currency exchange (#29): a transfer can credit to_account in another currency.
-- to_amount is in to_currency; both NULL for every other transaction, so existing rows are unchanged.
-- The rate is derived: amount (or orig_amount) / to_amount.
ALTER TABLE transactions ADD COLUMN to_currency TEXT;
ALTER TABLE transactions ADD COLUMN to_amount REAL;
