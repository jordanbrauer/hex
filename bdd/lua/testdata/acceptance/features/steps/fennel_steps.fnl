;; Fennel steps for the acceptance fixture, using the global DSL.
(When "^the Fennel step records \"([^\"]+)\"$"
  (fn [value]
    (set state.fennel value)))

(Then "^the Fennel state is \"([^\"]+)\"$"
  (fn [want]
    (when (not= (tostring state.fennel) want)
      (error (.. "fennel state = " (tostring state.fennel) ", want " want)))))
