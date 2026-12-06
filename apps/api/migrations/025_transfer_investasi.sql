-- Buying coins (or moving money into any investment asset) is a transfer, not spending (#31),
-- but belongs under Investasi: a built-in transfer category, seeded for every account.
-- in_budget = 0 like the out one; transfers never count toward the budget anyway.
INSERT OR IGNORE INTO categories (user_id, name, type, in_budget, custom)
  SELECT id, 'Investasi', 'transfer', 0, 0 FROM users;
