-- Runs once, when the container first creates its database, as SYS in the root.
-- SHOP owns the data; RUNBOOK_RO is the read-only user the tool connects as
-- (CREATE SESSION + SELECT grants + synonyms, nothing else), as in production.
ALTER SESSION SET CONTAINER = FREEPDB1;

CREATE USER shop IDENTIFIED BY shop QUOTA UNLIMITED ON users;

CREATE TABLE shop.transfer_prot (
  id         NUMBER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  ref_id     NUMBER(18) NOT NULL,
  status     NUMBER(4) NOT NULL,
  next_state VARCHAR2(30),
  timeean    DATE NOT NULL,
  timeneu    DATE NOT NULL,
  logged_at  TIMESTAMP WITH TIME ZONE,
  note       CLOB
);

-- 900000000000000001: above 2^53, so a float64 on the way would change it.
-- Order ...001 finished; ...002 stuck in 300 for hours; ...003 started today.
INSERT INTO shop.transfer_prot (ref_id, status, next_state, timeean, timeneu, logged_at, note)
  VALUES (900000000000000001, 100, 'RECEIVED', SYSDATE - 2, SYSDATE - 2 + 1/24,
          TIMESTAMP '2026-07-01 10:00:00 UTC', 'first');
INSERT INTO shop.transfer_prot (ref_id, status, next_state, timeean, timeneu, logged_at, note)
  VALUES (900000000000000001, 300, 'SENT', SYSDATE - 2 + 1/24, SYSDATE - 2 + 2/24, NULL, NULL);
INSERT INTO shop.transfer_prot (ref_id, status, next_state, timeean, timeneu, logged_at, note)
  VALUES (900000000000000001, 800, 'FINISHED', SYSDATE - 2 + 2/24, SYSDATE - 2 + 3/24, NULL, NULL);
INSERT INTO shop.transfer_prot (ref_id, status, next_state, timeean, timeneu, logged_at, note)
  VALUES (900000000000000002, 100, 'RECEIVED', SYSDATE - 10/24, SYSDATE - 9/24, NULL, NULL);
INSERT INTO shop.transfer_prot (ref_id, status, next_state, timeean, timeneu, logged_at, note)
  VALUES (900000000000000002, 300, 'SENT', SYSDATE - 9/24, SYSDATE - 8/24, NULL, NULL);
INSERT INTO shop.transfer_prot (ref_id, status, next_state, timeean, timeneu, logged_at, note)
  VALUES (900000000000000003, 100, 'RECEIVED', TRUNC(SYSDATE) + 1/24/60, TRUNC(SYSDATE) + 2/24/60, NULL, NULL);
COMMIT;

CREATE USER runbook_ro IDENTIFIED BY runbook_ro;
GRANT CREATE SESSION TO runbook_ro;
GRANT SELECT ON shop.transfer_prot TO runbook_ro;
CREATE SYNONYM runbook_ro.transfer_prot FOR shop.transfer_prot;
