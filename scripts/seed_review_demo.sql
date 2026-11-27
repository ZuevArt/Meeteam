-- Run only in the isolated meeteam-smoke database. All records are fictional.
BEGIN;
INSERT INTO import_cycles(id,status,requested_source,finished_at)
VALUES('qa:review-cycle','completed','demo',now()) ON CONFLICT DO NOTHING;
INSERT INTO staged_events(cycle_id,id,source_id,data)
SELECT 'qa:review-cycle','qa:review-'||suffix,'demo-'||suffix,
 jsonb_build_object('is_test',true,'id','qa:review-'||suffix,'source_id','demo-'||suffix,'source_name','Вымышленный источник '||upper(suffix),
 'title','Демо: городской хакатон для сравнения','description','Вымышленная карточка для проверки интерфейса. Никаких реальных мероприятий это решение не затрагивает.',
 'start_at','2030-02-10T09:00:00Z','end_at','2030-02-12T18:00:00Z','start_precision','datetime',
 'official_url','https://example.org/qa-event-'||suffix,'source_url','https://example.org/qa-source-'||suffix,
 'organizer','Демо-организатор','format','online','tags',jsonb_build_array('Демо','Go'))
FROM unnest(ARRAY['a','b']) suffix ON CONFLICT DO NOTHING;
INSERT INTO duplicate_reviews(id,cycle_id,candidate_id,candidate,matches)
SELECT 'qa:review-action-'||suffix,'qa:review-cycle','qa:review-'||suffix,data,
 jsonb_build_array('qa:review-'||CASE WHEN suffix='a' THEN 'b' ELSE 'a' END)
FROM unnest(ARRAY['a','b']) suffix JOIN staged_events ON id='qa:review-'||suffix AND cycle_id='qa:review-cycle'
ON CONFLICT DO NOTHING;
COMMIT;
