-- How a payout was made (card transfer, cash, other): shown as the payout title in the UI.
ALTER TABLE payouts ADD COLUMN method TEXT NOT NULL DEFAULT 'card';
