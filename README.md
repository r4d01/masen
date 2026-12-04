# masen

> ‘We can see, and they can’t. Take away our vision, and the superiority is gone.’
> – Walter Lucknor, *The Day of the Triffids*

Run untrusted software (scripts, build tools, AI agents, ...) on Linux in a sandbox that sees only the current folder, read-only system folders, the paths you mount, and the network hosts you allow. A single Go binary built on [bubblewrap](https://github.com/containers/bubblewrap).

## Why masen

In John Wyndham's *The Day of the Triffids*, Bill Masen works with triffids: useful but dangerous plants, kept staked so they can do no harm. `masen` does the same with untrusted software: you decide which tools, folders, files and network hosts a program can reach, and masen keeps it from harming the host. His colleague Walter Lucknor warned that people stay safe only while they can still see, so masen also shows on every run exactly what the program can reach.
