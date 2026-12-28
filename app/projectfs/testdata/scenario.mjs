// The life of a browser with tabs, for TestPhase of kept_js_test.go. open(options)
// opens a tab, tab.run(test, phase) runs the Go program in it to its end, and
// tab.close() closes it at once.
export async function scenario(open) {
  const first = await open()
  await first.run('TestFiles|TestWhatIsNotMounted')
  await first.run('TestPhase', 'write')

  const second = await open()
  await second.run('TestPhase', 'other tab')
  await first.close()
  await second.close()

  const third = await open()
  await third.run('TestPhase', 'rename')
  await third.close()

  const fourth = await open()
  await fourth.run('TestPhase', 'renamed')
  await fourth.run('TestPhase', 'order')
  await fourth.run('TestPhase', 'large')
  await fourth.close()

  const fifth = await open()
  await fifth.run('TestPhase', 'larger')
  await fifth.close()

  for (const broken of ['open', 'silent', 'read']) {
    const tab = await open({ broken })
    await tab.run('TestPhase', 'broken')
    await tab.close()
  }
  const apart = await open({ apart: true }) // without Web Locks
  await apart.run('TestPhase', 'apart')
  await apart.close()
  for (const phase of ['newer', 'older']) {
    const tab = await open()
    await tab.run('TestPhase', phase)
    await tab.close()
  }

  const sixth = await open()
  await sixth.run('TestPhase', 'untouched')
  await sixth.run('TestPhase', 'erase')
  await sixth.run('TestPhase', 'erased')
  await sixth.close()

  const full = await open({ full: true }) // another browser, with little room for this site
  await full.run('TestPhase', 'full')
  await full.close()

  const small = await open({ full: true })
  await small.run('TestPhase', 'unstored')
  await small.close()

  const bare = await open({ bare: true }) // without IndexedDB and Web Locks
  await bare.run('TestFiles|TestWhatIsNotMounted')
  await bare.run('TestPhase', 'memory')
  await bare.close()
}
