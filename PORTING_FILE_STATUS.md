# Porting File Status

The files of the original and what became of each. Those marked deleted were removed at cutover (version 0.22.1) and are at the tag `ruby-original`.
| Filename                                                | Disposition or Status |
|---------------------------------------------------------|-----------------------|
| ./.htaccess                                             | ported (phase 7): the `*.php` redirect to `/` is `redirectPHP` in `internal/web/pages.go`; deleted at cutover |
| ./admin.cgi                                             | ported (phase 7): `shintolin admin grant-ap` in `cmd/shintolin/main.go`; deleted at cutover |
| ./chat.cgi                                              | ported (phase 5, batch 2): `internal/web/chat.go`, `templates/chat.html`; deleted at cutover |
| ./cronjobs                                              | ported (phase 6): the schedules are `TickGroup.Period`, and `game.Scheduler` runs them inside the server; deleted at cutover |
| ./crons-ap.rb                                           | ported (phase 6): the `ap` group of `Turn.Tick` in `internal/game/ticks.go`; deleted at cutover |
| ./crons-day.rb                                          | ported (phase 6): the `day` group of `Turn.Tick` in `internal/game/ticks.go`; deleted at cutover |
| ./crons-hunger.rb                                       | ported (phase 6): the `hunger` group of `Turn.Tick` in `internal/game/ticks.go`; deleted at cutover |
| ./data.rb                                               | ported (phase 2): converted to `internal/data/data.json`; retired; deleted at cutover |
| ./data_guide                                            | not ported: kept as documentation |
| ./dbtemplate.sql                                        | ported (phase 2): `internal/store/schema.sql`; deleted at cutover |
| ./doc/classes/Animal.html                               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000398.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000399.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000400.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000401.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000402.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000403.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000404.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000405.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000406.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000407.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000408.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Animal.src/M000409.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.html                             | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000412.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000413.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000414.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000415.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000416.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000417.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000418.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000419.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000420.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000421.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000422.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000423.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000424.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000425.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000426.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000427.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000428.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000429.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000430.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000431.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000432.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000433.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000434.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Building.src/M000435.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/CGI.html                                  | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/CGI.src/M000396.html                      | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/CGI.src/M000397.html                      | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Class.html                                | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Class.src/M000377.html                    | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.html                               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000447.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000448.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000449.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000450.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000451.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000452.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000453.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000454.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000455.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000456.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000457.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Fields.src/M000458.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Float.html                                | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Float.src/M000410.html                    | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Float.src/M000411.html                    | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Foo.html                                  | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.html                             | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000436.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000437.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000438.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000439.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000440.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000441.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000442.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000443.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000444.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/NilClass.src/M000445.html                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.html                           | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000339.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000340.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000341.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000342.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000343.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000344.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000345.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000346.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000347.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000348.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000349.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000350.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000351.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000352.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000353.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000354.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000355.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000356.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000357.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000358.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000359.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000360.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000361.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000362.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000363.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000364.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000365.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000366.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000367.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000368.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000369.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000370.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000371.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Settlement.src/M000372.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/String.html                               | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/String.src/M000446.html                   | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.html                                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000378.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000379.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000380.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000381.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000382.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000383.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000384.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000385.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000386.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000387.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000388.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000389.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000390.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000391.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000392.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000393.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000394.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Tile.src/M000395.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Time.html                                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Time.src/M000373.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Time.src/M000374.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Time.src/M000375.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/Time.src/M000376.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.html                                 | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000307.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000308.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000309.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000310.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000311.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000312.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000313.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000314.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000315.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000316.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000317.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000318.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000319.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000320.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000321.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000322.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000323.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000324.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000325.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000326.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000327.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000328.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000329.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000330.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000331.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000332.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000333.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000334.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000335.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000336.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000337.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/classes/User.src/M000338.html                     | not ported: generated RDoc; deleted at cutover |
| ./doc/created.rid                                       | not ported: generated RDoc; deleted at cutover |
| ./doc/files/class_rb.html                               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/data_rb.html                                | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.html                           | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000159.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000160.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000161.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000162.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000163.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000164.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000165.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000166.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000167.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000168.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000169.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000170.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000171.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000172.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000173.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000174.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000175.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000176.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000177.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000178.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000179.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000180.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000181.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000182.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000183.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000184.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000185.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000186.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000187.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000188.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000189.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000190.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000191.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000192.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000193.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000194.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000195.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000196.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000197.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000198.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000199.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000200.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000201.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000202.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000203.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000204.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000205.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000206.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000207.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000208.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000209.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000210.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000211.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000212.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000213.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000214.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000215.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000216.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000217.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000218.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000219.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000220.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000221.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000222.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000223.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000224.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000225.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000226.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000227.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000228.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000229.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000230.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000231.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000232.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000233.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000234.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000235.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000236.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000237.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000238.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000239.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000240.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000241.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000242.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000243.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000244.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000245.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000246.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000247.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000248.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000249.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000250.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000251.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000252.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000253.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000254.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000255.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000256.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000257.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000258.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000259.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000260.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000261.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000262.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000263.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000264.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000265.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000266.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000267.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000268.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000269.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000270.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000271.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000272.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000273.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000274.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000275.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000276.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000277.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000278.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000279.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000280.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000281.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000282.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000283.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000284.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000285.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000286.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000287.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000288.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000289.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000290.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000291.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000292.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000293.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000294.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000295.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000296.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000297.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000298.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000299.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000300.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000301.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000302.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000303.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000304.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000305.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/functions_rb.src/M000306.html               | not ported: generated RDoc; deleted at cutover |
| ./doc/files/game_display_rb.html                        | not ported: generated RDoc; deleted at cutover |
| ./doc/files/importdb_rb.html                            | not ported: generated RDoc; deleted at cutover |
| ./doc/files/importdb_rb.src/M000151.html                | not ported: generated RDoc; deleted at cutover |
| ./doc/files/importdb_rb.src/M000152.html                | not ported: generated RDoc; deleted at cutover |
| ./doc/files/importdb_rb.src/M000153.html                | not ported: generated RDoc; deleted at cutover |
| ./doc/files/importdb_rb.src/M000154.html                | not ported: generated RDoc; deleted at cutover |
| ./doc/files/importdb_rb.src/M000155.html                | not ported: generated RDoc; deleted at cutover |
| ./doc/files/importdb_rb.src/M000156.html                | not ported: generated RDoc; deleted at cutover |
| ./doc/files/importdb_rb.src/M000157.html                | not ported: generated RDoc; deleted at cutover |
| ./doc/files/importdb_rb.src/M000158.html                | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.html                      | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000003.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000004.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000005.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000006.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000007.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000008.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000009.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000010.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000011.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000012.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000013.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000014.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000015.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000016.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000017.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000018.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000019.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000020.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000021.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000022.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000023.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000024.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000025.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000026.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000027.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000028.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000029.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000030.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000031.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000032.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000033.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000034.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000035.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000036.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000037.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000038.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000039.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000040.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000041.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000042.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000043.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000044.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000045.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000046.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000047.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000048.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000049.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000050.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000051.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000052.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000053.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000054.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000055.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000056.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000057.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000058.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000059.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000060.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000061.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000062.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000063.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000064.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000065.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000066.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000067.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000068.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000069.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000070.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000071.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000072.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000073.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000074.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000075.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000076.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000077.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000078.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000079.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000080.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000081.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000082.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000083.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000084.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000085.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000086.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000087.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000088.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000089.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000090.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000091.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000092.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000093.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000094.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000095.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000096.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000097.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000098.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000099.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000100.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000101.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000102.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000103.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000104.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000105.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000106.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000107.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000108.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000109.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000110.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000111.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000112.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000113.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000114.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000115.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000116.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000117.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000118.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000119.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000120.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000121.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000122.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000123.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000124.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000125.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000126.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000127.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000128.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000129.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000130.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000131.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000132.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000133.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000134.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000135.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000136.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000137.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000138.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000139.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000140.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000141.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000142.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000143.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000144.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000145.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000146.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000147.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000148.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000149.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/temp/functions_rb.src/M000150.html          | not ported: generated RDoc; deleted at cutover |
| ./doc/files/test_rb.html                                | not ported: generated RDoc; deleted at cutover |
| ./doc/fr_class_index.html                               | not ported: generated RDoc; deleted at cutover |
| ./doc/fr_file_index.html                                | not ported: generated RDoc; deleted at cutover |
| ./doc/fr_method_index.html                              | not ported: generated RDoc; deleted at cutover |
| ./doc/index.html                                        | not ported: generated RDoc; deleted at cutover |
| ./doc/rdoc-style.css                                    | not ported: generated RDoc; deleted at cutover |
| ./edit-map.cgi                                          | ported (phase 7): `internal/web/maps.go`, `templates/edit-map.html`; administrators only; deleted at cutover |
| ./functions-html.rb                                     | ported (phases 4 to 7): the view structs of `internal/web` and the templates under `internal/web/templates/`; deleted at cutover |
| ./functions-mysql.rb                                    | ported (phase 2): `internal/store`; queries are added as later phases need them; deleted at cutover |
| ./functions.rb                                          | ported (phases 3 to 7): auth, rules, descriptions, actions, the `tick_*` functions and the edits of the profile and settlement pages are in `internal/game` and `internal/web`; deleted at cutover |
| ./game.cgi                                              | ported (phases 3 to 5): `internal/web/game.go`; deleted at cutover |
| ./game_display.rb                                       | ported (phase 4): `internal/web/views.go`, `templates/game.html`; deleted at cutover |
| ./ideas                                                 | not ported: kept as documentation |
| ./images/parchmentbg.xcf                                | not ported: an image source file, not served |
| ./importdb.rb                                           | not ported: one-off migration from the PHP version; deleted at cutover |
| ./index.cgi                                             | ported (phase 3): `internal/web/index.go`, `templates/index.html`, `templates/news.html`; deleted at cutover |
| ./index.html                                            | not ported: redirect stub; deleted at cutover |
| ./internal/data/convert.rb                              | the record of how `data.json` was derived from `data.rb`; deleted at cutover |
| ./internal/data/data.json                               | new (phase 2): the static data, replacing `data.rb` |
| ./internal/store/schema.sql                             | new (phase 2): the SQLite schema, from `dbtemplate.sql` |
| ./internal/web/static/faq.html                          | moved from `./faq.html`; served at its old URL |
| ./internal/web/static/images/bw_huts.jpg                | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/cave_art.jpg               | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/favicon.ico                | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/map_27march.jpg            | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/map_7april.jpg             | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_afield.jpg               | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_beach.jpg                | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_denseforest.jpg          | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_dirt.jpg                 | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_dwater.jpg               | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_efield.jpg               | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_flood.jpg                | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_forest.jpg               | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_grass.jpg                | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_grey.jpg                 | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_hill.jpg                 | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_hill1_side.jpg           | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_hill1_top.jpg            | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_hill2_side.jpg           | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_hill2_top.jpg            | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_hill3_side.jpg           | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_hill3_top.jpg            | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_huts.jpg                 | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_lightforest.jpg          | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_lightgrey.jpg            | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_marsh.jpg                | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_ocean.jpg                | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_rapids.jpg               | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_river.jpg                | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_road.jpg                 | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_rshore.jpg               | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_sfield.jpg               | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_spring.jpg               | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/p_wilderness.jpg           | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/parchmentbg.jpg            | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/parchmentbg_dark.jpg       | moved from `./images/`; served at its old URL |
| ./internal/web/static/images/settlement_boundaries.jpg  | moved from `./images/`; served at its old URL |
| ./internal/web/static/shintolin.css                     | moved from `./shintolin.css`; served at its old URL |
| ./internal/web/templates/chat.html                      | new (phase 5, batch 2): the page of `chat.cgi` |
| ./internal/web/templates/edit-map.html                  | new (phase 7): the page of `edit-map.cgi` |
| ./internal/web/templates/game.html                      | new (phase 4): the page of `game.cgi` and `game_display.rb` |
| ./internal/web/templates/index.html                     | new (phase 3): the page of `index.cgi` |
| ./internal/web/templates/map.html                       | new (phase 7): the page of `map.cgi`, and the map table that the game screen and the editor share |
| ./internal/web/templates/markov.html                    | new (phase 7): the page of `markov.cgi` |
| ./internal/web/templates/news.html                      | new (phase 3): the news box of `index.cgi` |
| ./internal/web/templates/profile.html                   | new (phase 7): the page of `profile.cgi` |
| ./internal/web/templates/rankings.html                  | new (phase 7): the page of `rankings.cgi` |
| ./internal/web/templates/settle.html                    | new (phase 7): the page of `settle.cgi` |
| ./internal/web/templates/settlement.html                | new (phase 7): the page of `settlement.cgi` |
| ./internal/web/templates/skills.html                    | new (phase 5, batch 7): the page of `skills.cgi` |
| ./internal/web/templates/terrain.html                   | new (phase 7): the page of `terrain.cgi` |
| ./internal/web/templates/world.html                     | new (phase 7): the page of `world.cgi` |
| ./LICENSE                                               | kept |
| ./map.cgi                                               | ported (phase 7): `internal/web/maps.go`, `templates/map.html`; deleted at cutover |
| ./markov.cgi                                            | ported (phase 7): `internal/game/markov.go`, `internal/web/maps.go`, `templates/markov.html`; deleted at cutover |
| ./mondo.cgi                                             | ported (phase 7): `shintolin admin set-donor` and `admin donors` in `cmd/shintolin/main.go`; deleted at cutover |
| ./mysql-connect.rb                                      | not ported: replaced by `store.Open`; never tracked by Git (it held credentials) |
| ./profile.cgi                                           | ported (phase 7): `internal/web/profile.go`, `internal/game/profile.go`, `templates/profile.html`; deleted at cutover |
| ./rankings.cgi                                          | ported (phase 7): `internal/web/rankings.go`, `templates/rankings.html`; deleted at cutover |
| ./README                                                | kept; to be updated at cutover (phase 8) |
| ./settle.cgi                                            | ported (phase 7): `internal/web/maps.go`, `templates/settle.html`; `can_settle?` is `Turn.CanSettle`; deleted at cutover |
| ./settlement.cgi                                        | ported (phase 7): `internal/web/settlement.go`, `internal/game/profile.go`, `templates/settlement.html`; deleted at cutover |
| ./signup.cgi                                            | ported (phase 3): `internal/web/index.go`, `internal/game/signup.go`; deleted at cutover |
| ./skills.cgi                                            | ported (phase 5, batch 7): `internal/web/skills.go`, `internal/game/skills.go`, `templates/skills.html`; deleted at cutover |
| ./suggestions                                           | not ported: kept as documentation |
| ./techtree                                              | not ported: kept as documentation |
| ./terrain.cgi                                           | ported (phase 7): `internal/web/maps.go`, `templates/terrain.html`; administrators only; deleted at cutover |
| ./test.rb                                               | reviewed (0.22.0): each of its 25 cases has a Go counterpart, except `test_mysql_max_id` (MySQL plumbing that SQLite does not need); `test_has_items?` is covered through the `You need ...` messages of `craft` and `build`; deleted at cutover |
| ./tropes.txt                                            | not ported: kept as documentation |
| ./world.cgi                                             | ported (phase 7): `internal/web/maps.go`, `templates/world.html`; deleted at cutover |
