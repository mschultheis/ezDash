export interface Clock {
  now(): number
  setTimeout(fn: () => void, ms: number): unknown
  clearTimeout(t: unknown): void
}

const realClock: Clock = {
  now: () => Date.now(),
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (t) => clearTimeout(t as ReturnType<typeof setTimeout>),
}

/**
 * Runs an abortable job at most once per `minMs`. A trigger inside the window
 * schedules one trailing run at the window's end, so no change is lost. A new
 * run aborts the previous one; dispose() aborts and stops everything.
 */
export class Throttled {
  private last = -Infinity
  private timer: unknown = null
  private ctrl: AbortController | null = null
  private disposed = false

  constructor(
    private run: (signal: AbortSignal) => void | Promise<void>,
    private minMs = 15000,
    private clock: Clock = realClock,
  ) {}

  trigger(): void {
    if (this.disposed || this.timer !== null) return
    const wait = this.last + this.minMs - this.clock.now()
    if (wait <= 0) this.fire()
    else this.timer = this.clock.setTimeout(() => this.fire(), wait)
  }

  private fire(): void {
    this.timer = null
    if (this.disposed) return
    this.last = this.clock.now()
    this.ctrl?.abort()
    const ctrl = new AbortController()
    this.ctrl = ctrl
    void this.run(ctrl.signal)
  }

  dispose(): void {
    this.disposed = true
    if (this.timer !== null) this.clock.clearTimeout(this.timer)
    this.timer = null
    this.ctrl?.abort()
    this.ctrl = null
  }
}
