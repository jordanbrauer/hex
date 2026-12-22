INSERT INTO authors (id, name) VALUES ('a1', 'Alice'), ('a2', 'Bob');
INSERT INTO tags (id, label) VALUES ('t1', 'Go'), ('t2', 'SQL');
INSERT INTO posts (id, author_id, title) VALUES
    ('p1', 'a1', 'First'),
    ('p2', 'a2', 'Second'),
    ('p3', 'a1', 'Third');
INSERT INTO comments (id, post_id, author_id, body) VALUES
    ('c1', 'p1', 'a2', 'Nice'),
    ('c2', 'p1', 'a1', 'Thanks'),
    ('c3', 'p2', 'a1', 'Cool'),
    ('c4', 'p3', 'a2', 'Hmm');
INSERT INTO post_tag (post_id, tag_id) VALUES
    ('p1', 't1'),
    ('p1', 't2'),
    ('p2', 't2');
