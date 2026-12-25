-- chat_activity: how much each member wrote in the WG group, per calendar
-- month (Europe/Berlin; month is its first day). commands counts the bot
-- commands the bot answers, messages everything else they posted. Only the
-- counts are kept: no text, no names.
CREATE TABLE chat_activity (
    tg_user_id BIGINT  NOT NULL,
    month      DATE    NOT NULL,
    messages   INTEGER NOT NULL DEFAULT 0,
    commands   INTEGER NOT NULL DEFAULT 0,
    CONSTRAINT chat_activity_pk          PRIMARY KEY (tg_user_id, month),
    CONSTRAINT chat_activity_month_check CHECK (EXTRACT(DAY FROM month) = 1)
);
