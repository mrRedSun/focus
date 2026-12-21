-- Reddit sibling domains whose names resolve straight to Reddit's own Fastly
-- addresses (no CNAME to reddit.map.fastly.net), found live: scrolling Reddit
-- for 6 minutes counted 0 because webview.devvit.net (Reddit's developer
-- platform, loaded inside Reddit) answered the same four addresses, so every
-- lookup was a sighting outside the catalogue and made them ambiguous. The
-- seed has these names for new databases; this adds them to an existing
-- group named "Reddit", once, unless a group already lists the suffix.
INSERT INTO group_domains (group_id, suffix, class)
SELECT g.id, s.suffix, 'strong'
FROM groups g, (SELECT 'devvit.net' AS suffix UNION ALL SELECT 'redditblog.com'
                UNION ALL SELECT 'reddithelp.com' UNION ALL SELECT 'redditgifts.com') s
WHERE g.name = 'Reddit'
  AND NOT EXISTS (SELECT 1 FROM group_domains d WHERE d.suffix = s.suffix);
