package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/waldnzwrld/nvim-mcp/internal/nvimc"
)

type windowIn struct {
	Command string `json:"command" jsonschema:"one of: split, vsplit, only, close, resize, or 'wincmd h|j|k|l'"`
	Width   *int   `json:"width,omitempty" jsonschema:"new width in columns (with command=resize; vertical splits only)"`
	Height  *int   `json:"height,omitempty" jsonschema:"new height in rows (with command=resize)"`
	Anchor  string `json:"anchor,omitempty" jsonschema:"edge that stays fixed on resize: top (default) or bottom for height, left (default) or right for width; needs Nvim 0.13+"`
}

type cursorPos struct {
	Line int `json:"line" jsonschema:"1-based line"`
	Col  int `json:"col" jsonschema:"1-based column"`
}

type multicursorIn struct {
	Action    string      `json:"action" jsonschema:"one of: add, list, clear"`
	Positions []cursorPos `json:"positions,omitempty" jsonschema:"cursors to add in the current buffer (with action=add)"`
}

type markIn struct {
	Mark   string `json:"mark" jsonschema:"a single lowercase letter a-z"`
	Line   int    `json:"line" jsonschema:"1-based line"`
	Column int    `json:"column" jsonschema:"1-based column"`
}

type registerIn struct {
	Register string `json:"register" jsonschema:"register name (a-z or the unnamed register \")"`
	Content  string `json:"content" jsonschema:"text to store in the register"`
}

type visualIn struct {
	StartLine   int `json:"startLine" jsonschema:"1-based start line"`
	StartColumn int `json:"startColumn" jsonschema:"1-based start column"`
	EndLine     int `json:"endLine" jsonschema:"1-based end line"`
	EndColumn   int `json:"endColumn" jsonschema:"1-based end column"`
}

type jumpIn struct {
	Direction string `json:"direction" jsonschema:"one of: back, forward, list"`
}

// openAtIn / vim_open_at ports the open-at-location skill.
type openAtIn struct {
	File string `json:"file" jsonschema:"file path to open"`
	Line int    `json:"line" jsonschema:"1-based line to jump to"`
	Col  *int   `json:"col,omitempty" jsonschema:"optional 1-based column (default 1)"`
}

const luaWindow = `
local c, w, h, anchor = ...
local simple = {split = 'split', vsplit = 'vsplit', only = 'only', close = 'close'}
if simple[c] then vim.cmd(simple[c]); return 'ok: ' .. c end
local d = c:match('^wincmd%s+([hjkl])$')
if d then vim.cmd('wincmd ' .. d); return 'ok: ' .. c end
if c == 'resize' then
  w = type(w) == 'number' and w or -1
  h = type(h) == 'number' and h or -1
  local ok, err, note
  if vim.api.nvim_win_resize then
    ok, err = pcall(vim.api.nvim_win_resize, 0, w, h, {anchor = anchor ~= '' and anchor or nil})
  else
    ok, err = pcall(function()
      if w >= 0 then vim.api.nvim_win_set_width(0, w) end
      if h >= 0 then vim.api.nvim_win_set_height(0, h) end
    end)
    if anchor ~= '' then note = ' (anchor ignored: needs Nvim 0.13+)' end
  end
  if not ok then return 'error: ' .. tostring(err) end
  return string.format('ok: resized to %dx%d%s', vim.api.nvim_win_get_width(0), vim.api.nvim_win_get_height(0), note or '')
end
return 'error: unknown window command: ' .. c
`

// luaMulticursor drives Nvim 0.13 multicursor: extra cursors are extmarks in
// the "nvim.multicursor" namespace (:help mcursor-api).
const luaMulticursor = `
local action, pos = ...
if vim.fn.has('nvim-0.13') == 0 then return 'error: multicursor needs Nvim 0.13+' end
local buf = vim.api.nvim_get_current_buf()
local ns = vim.api.nvim_create_namespace('nvim.multicursor')
if action == 'add' then
  if type(pos) ~= 'table' or #pos == 0 then return 'error: add requires positions' end
  for i, p in ipairs(pos) do
    local ok, err = pcall(vim.api.nvim_buf_set_extmark, buf, ns, p[1] - 1, p[2] - 1, {})
    if not ok then
      return string.format('error: at %d:%d (added %d): %s', p[1], p[2], i - 1, tostring(err))
    end
  end
  return string.format('added %d cursor(s)', #pos)
elseif action == 'list' then
  local marks = vim.api.nvim_buf_get_extmarks(buf, ns, 0, -1, {})
  if #marks == 0 then return 'no cursors' end
  local out = {}
  for i, m in ipairs(marks) do out[i] = string.format('%d:%d', m[2] + 1, m[3] + 1) end
  return table.concat(out, '\n')
elseif action == 'clear' then
  vim.api.nvim_buf_clear_namespace(buf, ns, 0, -1)
  return 'cursors cleared'
end
return 'error: action must be add, list, or clear'
`

const luaMark = `
local mark, line, col = ...
local buf = vim.api.nvim_get_current_buf()
local ok, err = pcall(vim.api.nvim_buf_set_mark, buf, mark, line, col - 1, {})
if not ok then return 'error: ' .. tostring(err) end
return string.format("mark '%s set at %d:%d", mark, line, col)
`

const luaRegister = `
local reg, content = ...
vim.fn.setreg(reg, content)
return 'register ' .. reg .. ' set'
`

const luaVisual = `
local sl, sc, el, ec = ...
vim.cmd(string.format('normal! %dG%d|v%dG%d|', sl, sc, el, ec))
return string.format('visual %d:%d-%d:%d', sl, sc, el, ec)
`

const luaJump = `
local dir = ...
if dir == 'back' then
  vim.cmd([[execute "normal! \<C-o>"]])
  return 'jumped back'
elseif dir == 'forward' then
  vim.cmd([[execute "normal! \<C-i>"]])
  return 'jumped forward'
elseif dir == 'list' then
  local jl = vim.fn.getjumplist()
  local out = {}
  for _, v in ipairs(jl[1]) do
    local n = ''
    if v.bufnr and v.bufnr > 0 then n = vim.api.nvim_buf_get_name(v.bufnr) end
    out[#out+1] = string.format('%s:%d:%d', n, v.lnum, v.col)
  end
  if #out == 0 then return 'empty jump list' end
  return table.concat(out, '\n')
end
return 'error: direction must be back, forward, or list'
`

const luaOpenAt = luaOpenHelpers + `
local fname, line, col = ...
if type(col) ~= 'number' then col = 1 end -- omitted col arrives as vim.NIL (truthy userdata)
local win = show_file(fname, find_buf(fname))
pcall(vim.api.nvim_win_set_cursor, win, {line, col - 1})
vim.api.nvim_win_call(win, function() vim.cmd('normal! zz') end)
return string.format('opened %s at %d:%d', fname, line, col)
`

func registerWindows(s *mcp.Server, c *nvimc.Client) {
	addText(s, "vim_window",
		"Manipulate windows: split, vsplit, only, close, resize (width/height, optional anchor edge), or move focus with 'wincmd h|j|k|l'.",
		func(_ context.Context, in windowIn) (string, error) {
			var out string
			err := c.Lua(luaWindow, &out, in.Command, optInt(in.Width), optInt(in.Height), in.Anchor)
			return out, err
		})

	addText(s, "vim_multicursor",
		"Multiple cursors (Nvim 0.13+) in the current buffer: add cursors at 1-based line/col positions for the human to edit at once, list them, or clear them.",
		func(_ context.Context, in multicursorIn) (string, error) {
			pos := make([][2]int, len(in.Positions))
			for i, p := range in.Positions {
				pos[i] = [2]int{p.Line, p.Col}
			}
			var out string
			err := c.Lua(luaMulticursor, &out, in.Action, pos)
			return out, err
		})

	addText(s, "vim_mark",
		"Set a named mark (a-z) at a position.",
		func(_ context.Context, in markIn) (string, error) {
			var out string
			err := c.Lua(luaMark, &out, in.Mark, in.Line, in.Column)
			return out, err
		})

	addText(s, "vim_register",
		"Set the content of a register.",
		func(_ context.Context, in registerIn) (string, error) {
			var out string
			err := c.Lua(luaRegister, &out, in.Register, in.Content)
			return out, err
		})

	addText(s, "vim_visual",
		"Create a visual-mode selection between two positions.",
		func(_ context.Context, in visualIn) (string, error) {
			var out string
			err := c.Lua(luaVisual, &out, in.StartLine, in.StartColumn, in.EndLine, in.EndColumn)
			return out, err
		})

	addText(s, "vim_jump",
		"Navigate the jump list: back, forward, or list.",
		func(_ context.Context, in jumpIn) (string, error) {
			var out string
			err := c.Lua(luaJump, &out, in.Direction)
			return out, err
		})

	addText(s, "vim_open_at",
		"Open a file and jump the cursor to a line:col to surface a finding to the human. (Skill: open-at-location.)",
		func(_ context.Context, in openAtIn) (string, error) {
			var out string
			err := c.Lua(luaOpenAt, &out, in.File, in.Line, optInt(in.Col))
			return out, err
		})
}
