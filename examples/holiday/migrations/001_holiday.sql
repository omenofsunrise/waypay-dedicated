CREATE SCHEMA ext_holiday;
CREATE FUNCTION ext_holiday.grant_holiday(envelope jsonb) RETURNS boolean
LANGUAGE plpgsql AS $$
BEGIN
 IF envelope #>> '{payload,module}' IS DISTINCT FROM 'holiday' THEN RETURN true; END IF;
 IF envelope #>> '{payload,code}' IS DISTINCT FROM 'granted' THEN RETURN false; END IF;
 RETURN sales.defer_schedule(envelope, 'holiday', 30);
END
$$;
