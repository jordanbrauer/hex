-- Never reached: the paired up migration always fails, leaving the database
-- dirty at version 1.
DROP TABLE IF EXISTS broken_widgets;
