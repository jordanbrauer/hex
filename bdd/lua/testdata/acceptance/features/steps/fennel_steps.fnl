;; Fennel steps for the acceptance fixture.
(local bdd (require :bdd))

(local ok_record (bdd.when "^the Fennel step records \"([^\"]+)\"$"
  (fn [value]
    (set state.fennel value))))
(when (not ok_record) (error "fennel when registration failed"))

(local ok_check (bdd.then "^the Fennel state is \"([^\"]+)\"$"
  (fn [want]
    (when (not= (tostring state.fennel) want)
      (error (.. "fennel state = " (tostring state.fennel) ", want " want))))))
(when (not ok_check) (error "fennel then registration failed"))
