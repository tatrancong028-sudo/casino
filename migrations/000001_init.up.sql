CREATE TABLE users (
    id UUID PRIMARY KEY,
    telegram_user_id BIGINT NOT NULL UNIQUE,
    display_name TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'locked')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE wallets (
    user_id UUID PRIMARY KEY REFERENCES users (id),
    balance BIGINT NOT NULL DEFAULT 0 CHECK (balance >= 0),
    version BIGINT NOT NULL DEFAULT 1
);

CREATE TABLE ledger_entries (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users (id),
    delta BIGINT NOT NULL,
    balance_after BIGINT NOT NULL,
    type TEXT NOT NULL CHECK (type IN ('admin_credit', 'admin_debit', 'bet_hold', 'bet_win', 'bet_refund')),
    ref_type TEXT NOT NULL CHECK (ref_type IN ('admin_request', 'bet')),
    ref_id UUID NOT NULL,
    request_id UUID NOT NULL UNIQUE,
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ledger_entries_user_created_idx ON ledger_entries (user_id, created_at DESC, id DESC);

CREATE TABLE rooms (
    id TEXT PRIMARY KEY,
    game TEXT NOT NULL CHECK (game IN ('taixiu', 'baccarat', 'xocdia', 'slot')),
    status TEXT NOT NULL CHECK (status IN ('open', 'closed')),
    config JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE TABLE rounds (
    id UUID PRIMARY KEY,
    room_id TEXT NOT NULL REFERENCES rooms (id),
    game TEXT NOT NULL,
    seq BIGINT NOT NULL,
    phase TEXT NOT NULL CHECK (phase IN ('betting', 'locked', 'settled')),
    result JSONB,
    betting_closes_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    settled_at TIMESTAMPTZ,
    UNIQUE (room_id, seq)
);

CREATE INDEX rounds_room_seq_idx ON rounds (room_id, seq DESC);
CREATE INDEX rounds_recovery_idx ON rounds (phase, settled_at);

CREATE TABLE bets (
    id UUID PRIMARY KEY,
    round_id UUID NOT NULL REFERENCES rounds (id),
    user_id UUID NOT NULL REFERENCES users (id),
    client_bet_id UUID NOT NULL,
    market TEXT NOT NULL,
    stake BIGINT NOT NULL CHECK (stake > 0),
    status TEXT NOT NULL CHECK (status IN ('held', 'won', 'lost', 'refunded', 'void')),
    payout BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, client_bet_id)
);

CREATE INDEX bets_round_idx ON bets (round_id);
CREATE INDEX bets_round_user_idx ON bets (round_id, user_id);

INSERT INTO rooms (id, game, status, config) VALUES
(
    'taixiu:lobby',
    'taixiu',
    'open',
    $${
        "min_bet": 1000,
        "max_bet": 10000000,
        "betting_seconds": 30,
        "intermission_seconds": 5,
        "rake_bps": 200,
        "payouts": {"tai": 1, "xiu": 1}
    }$$::jsonb
),
(
    'baccarat:lobby',
    'baccarat',
    'open',
    $${
        "min_bet": 1000,
        "max_bet": 10000000,
        "betting_seconds": 25,
        "intermission_seconds": 8,
        "rake_bps": 0,
        "banker_commission_bps": 500,
        "tie_odds": 8,
        "tie_push": true
    }$$::jsonb
),
(
    'xocdia:lobby',
    'xocdia',
    'open',
    $${
        "min_bet": 1000,
        "max_bet": 10000000,
        "betting_seconds": 30,
        "intermission_seconds": 5,
        "rake_bps": 200,
        "payouts": {
            "chan": 1,
            "le": 1,
            "red_0": 15,
            "red_1": 3,
            "red_2": 2,
            "red_3": 3,
            "red_4": 15
        }
    }$$::jsonb
),
(
    'slot:http',
    'slot',
    'closed',
    $${
        "min_bet": 1000,
        "max_bet": 100000,
        "rtp_bps": 9400,
        "reels": 5,
        "rows": 3,
        "max_lines": 5,
        "weights": {"W": 2, "7": 4, "B": 6, "P": 9, "O": 12, "L": 15, "C": 16},
        "paytable": {
            "W": {"3": 124, "4": 388, "5": 1550},
            "7": {"3": 62, "4": 186, "5": 620},
            "B": {"3": 31, "4": 93, "5": 279},
            "P": {"3": 19, "4": 56, "5": 155},
            "O": {"3": 12, "4": 37, "5": 99},
            "L": {"3": 8, "4": 22, "5": 56},
            "C": {"3": 5, "4": 12, "5": 31}
        },
        "paylines": [
            [1, 1, 1, 1, 1],
            [0, 0, 0, 0, 0],
            [2, 2, 2, 2, 2],
            [0, 1, 2, 1, 0],
            [2, 1, 0, 1, 2]
        ]
    }$$::jsonb
);
