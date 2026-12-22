# v1 has no lifecycle hooks and no forge integration

git-worktui sets itself apart from Worktrunk and similar tools by being a small, fast TUI dashboard built on native git. v1 deliberately leaves out lifecycle hooks (post-create setup, per-worktree ports, templating) and forge integration (PR or CI status, AI summaries). Those features are where tools like this grow complex, and agents can run setup steps themselves. They may be reconsidered after v1, but not added piecemeal.
