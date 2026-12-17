;; Fennel hook fixture: exercises require("repl") through the Fennel compiler.
(local repl (require :repl))

(local ok_cmd (repl.command "fennelcmd" "Command registered from Fennel"
  (fn [ctx args]
    (.. "fennel-command:" (tostring ctx.mode)))))

(local ok_hud (repl.hud "fennel_hud"
  (fn [ctx]
    (.. "fennel-hud:" (tostring ctx.mode)))
  {:order 40 :align "right"}))

(when (not ok_cmd) (error "fennel command registration failed"))
(when (not ok_hud) (error "fennel hud registration failed"))
