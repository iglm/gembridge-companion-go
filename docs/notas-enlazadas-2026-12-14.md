# Notas enlazadas (cosecha de ideas de zk, 2026-12-14)

Solo ideas, cero codigo GPL de zk; implementacion propia MIT en
`internal/notas` para reportes de misiones y decisiones:

1. ID unico en frontmatter y enlaces `[[id]]` entre notas.
2. Plantillas por tipo: mision, decision, friccion, leccion, nota.
3. Busqueda por etiquetas (`ByTag`).
4. Auditoria: enlaces rotos, huerfanas, IDs duplicados y backlinks.
5. Indice Markdown generado automaticamente (`IndexMarkdown`).

Ideas adicionales cosechadas, aun sin implementar: nota diaria, alias
(ya soportado en parseo), busquedas guardadas, integracion con editor/LSP,
configuracion por carpeta y deteccion de menciones sin enlace.
