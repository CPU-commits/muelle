-- La retención de logs de cada app (contrato §2.9): el job "retención de
-- logs" de deploy borra los contenedores detenidos de las tareas viejas, y con
-- ellos sus logs. log_keep_deploys conserva los de los últimos N deploys de
-- cada servicio; log_keep_days borra los de las tareas que se detuvieron hace
-- más de X días. Se borra lo que no cumpla cualquiera de las dos. 0 es "sin
-- límite" en esa regla, y con las dos en 0 (por defecto) no se borra nada,
-- como antes de esta migración. Es una migración nueva para que corra también
-- sobre una base que ya tiene apps.

ALTER TABLE apps ADD COLUMN log_keep_deploys INTEGER NOT NULL DEFAULT 0
  CHECK (log_keep_deploys BETWEEN 0 AND 100);
ALTER TABLE apps ADD COLUMN log_keep_days INTEGER NOT NULL DEFAULT 0
  CHECK (log_keep_days BETWEEN 0 AND 365);
