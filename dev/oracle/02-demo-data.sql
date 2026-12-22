-- Demo volume for the charts: 300 orders over the last three days, each
-- walking RECEIVED -> SENT -> ACKED -> FINISHED; some stop early or fail.
ALTER SESSION SET CONTAINER = FREEPDB1;

DECLARE
  t      DATE;
  steps  PLS_INTEGER;
  st     NUMBER;
  nxt    VARCHAR2(30);
BEGIN
  DBMS_RANDOM.SEED(42);
  FOR i IN 1 .. 300 LOOP
    t := SYSDATE - DBMS_RANDOM.VALUE(0, 3);
    steps := CASE WHEN DBMS_RANDOM.VALUE < 0.15 THEN TRUNC(DBMS_RANDOM.VALUE(1, 3)) ELSE 4 END;
    FOR s IN 1 .. steps LOOP
      st  := CASE s WHEN 1 THEN 100 WHEN 2 THEN 300 WHEN 3 THEN 500 ELSE 800 END;
      nxt := CASE s WHEN 1 THEN 'RECEIVED' WHEN 2 THEN 'SENT' WHEN 3 THEN 'ACKED' ELSE 'FINISHED' END;
      IF s = 3 AND DBMS_RANDOM.VALUE < 0.05 THEN
        st := 900; nxt := 'ERROR';
      END IF;
      INSERT INTO shop.transfer_prot (ref_id, status, next_state, timeean, timeneu)
        VALUES (910000000000000000 + i, st, nxt, t, t + DBMS_RANDOM.VALUE(1, 40) / 1440);
      t := t + DBMS_RANDOM.VALUE(1, 40) / 1440;
      EXIT WHEN st = 900;
    END LOOP;
  END LOOP;
  COMMIT;
END;
/
