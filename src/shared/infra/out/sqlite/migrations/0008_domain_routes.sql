-- Reglas de ruta de los dominios (contrato §3.2): lo que pide path_prefix, o
-- algo debajo de path_prefix/, va a target_service:target_port de app_id, una
-- app del mismo proyecto y stage que el dominio (Caddy solo comparte red con
-- ese stage). Lo que no coincide con ninguna regla va al destino del dominio.
-- Es una migración nueva, y no un cambio a 0003_ingress.sql, para que corra
-- también sobre una base que ya tiene dominios.

CREATE TABLE domain_routes (
  id             INTEGER PRIMARY KEY,
  -- CASCADE: borrar el dominio borra sus reglas.
  domain_id      INTEGER NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
  -- Empieza con /, sin / al final, normalizado (entity.ValidatePathPrefix).
  path_prefix    TEXT    NOT NULL,
  -- RESTRICT: una app que es destino de una regla no se borra, como una app
  -- con dominios; catalog lo revisa antes de hacer docker stack rm.
  app_id         INTEGER NOT NULL REFERENCES apps(id) ON DELETE RESTRICT,
  -- El nombre corto del servicio (el de la app en una app de formulario).
  target_service TEXT    NOT NULL,
  target_port    INTEGER NOT NULL CHECK (target_port BETWEEN 1 AND 65535),
  UNIQUE (domain_id, path_prefix)
);
CREATE INDEX domain_routes_app ON domain_routes(app_id);
