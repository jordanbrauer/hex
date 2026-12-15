;; Fennel exports use top-level globals too; a bare (fn ...) would stay local.
(global fennel_label (fn [value] (.. "fennel:" value)))
(global docs_edition "demo edition")
