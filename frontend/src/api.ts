export interface Project {
  Source: string
  Title: string
  Theme: '松间' | '夜航'
  Repository: string
  Selected: string[]
}
export interface Note {
  Path: string
  Title: string
  Modified: string
  Issue: string
  Draft: boolean
}
export interface Document {
  Text: string
  Revision: string
}
export interface Workspace {
  Project: Project
  Notes: Note[]
  HasOutput: boolean
}
interface Bridge {
  Load(): Promise<Workspace>
  Choose(): Promise<Workspace>
  Save(p: Project): Promise<void>
  Read(name: string): Promise<Document>
  Edit(name: string, d: Document): Promise<Document>
  Dirty(value: boolean): Promise<void>
  Stop(): Promise<void>
  Open(name: string, mode: 'external' | 'locate' | 'output'): Promise<void>
  Run(p: Project, action: string, name: string, text: string): Promise<{ Message: string; URL: string }>
}
declare global {
  interface Window {
    go: { main: { App: Bridge } }
  }
}
export const api = () => window.go.main.App
