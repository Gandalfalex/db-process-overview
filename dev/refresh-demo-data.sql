-- Moves the demo data forward in time, so "today", "last 3 days" and "stuck
-- for hours" mean the same as on the day it was seeded. Run as SYS by
-- make dev-db-refresh (also part of dev-db-up and test-integration). It
-- sits outside dev/oracle, which the container runs on first start.
--
-- Two anchors, since the two seed files may have run on different days:
-- the fixed orders (ref_id 9000...) by order ...002, whose first row was
-- written at seed time - 10 h; the demo orders (9100...) by their newest
-- start, which lies just before their seed time. Order ...003 then goes
-- back to one minute past midnight today. Running it twice moves nothing.
ALTER SESSION SET CONTAINER = FREEPDB1;
SET FEEDBACK OFF
SET SERVEROUTPUT ON
DECLARE
  shift NUMBER;
BEGIN
  SELECT SYSDATE - (MIN(timeean) + 10/24) INTO shift
    FROM shop.transfer_prot WHERE ref_id = 900000000000000002;
  UPDATE shop.transfer_prot SET timeean = timeean + shift, timeneu = timeneu + shift
    WHERE ref_id < 910000000000000000;
  UPDATE shop.transfer_prot SET timeean = TRUNC(SYSDATE) + 1/1440, timeneu = TRUNC(SYSDATE) + 2/1440
    WHERE ref_id = 900000000000000003;
  DBMS_OUTPUT.PUT_LINE('fixed orders moved by ' || ROUND(NVL(shift, 0) * 24, 1) || ' h');

  SELECT SYSDATE - MAX(timeean) INTO shift
    FROM shop.transfer_prot WHERE ref_id >= 910000000000000000 AND status = 100;
  UPDATE shop.transfer_prot SET timeean = timeean + shift, timeneu = timeneu + shift
    WHERE ref_id >= 910000000000000000;
  DBMS_OUTPUT.PUT_LINE('demo orders moved by ' || ROUND(NVL(shift, 0) * 24, 1) || ' h');
  COMMIT;
END;
/
EXIT
